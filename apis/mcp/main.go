package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"bizMate/agents"
	agentmcp "bizMate/mcp"
	"bizMate/repository"
	"bizMate/services/ratelimit"
	"bizMate/dbx"
	"bizMate/env"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
)

var elicitations = agentmcp.NewElicitationBroker()

// newElicitationID is a test seam so the SSE test knows the id before the stream starts.
var newElicitationID = uuid.NewString

func SetupHTTP(mux *http.ServeMux) {
	httpx.Route(mux, "POST /mcp", httpx.Handler(handle))
}

func initializeCapabilities(body []byte) (agentmcp.Capabilities, bool) {
	var request struct {
		Method string `json:"method"`
		Params struct {
			Capabilities struct {
				Elicitation json.RawMessage `json:"elicitation"`
			} `json:"capabilities"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &request) != nil || request.Method != "initialize" {
		return agentmcp.Capabilities{}, false
	}
	raw := request.Params.Capabilities.Elicitation
	return agentmcp.Capabilities{Elicitation: len(raw) > 0 && string(raw) != "null"}, true
}

func toolName(body []byte) string {
	var call struct {
		Method string `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &call) != nil {
		return ""
	}
	if call.Params.Name != "" {
		return call.Params.Name
	}
	return call.Method
}

func toolText(id json.RawMessage, text string, isError bool) []byte {
	raw, _ := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]interface{}{
			"content": []map[string]string{{"type": "text", "text": text}},
			"isError": isError,
		},
	})
	return raw
}

// approvalFailure maps a decision error to the stable code the client sees.
func approvalFailure(id json.RawMessage, err error) []byte {
	code := "approval_failed"
	switch {
	case errors.Is(err, agents.ErrApprovalStale):
		code = "approval_stale"
	case errors.Is(err, agents.ErrApprovalBudget):
		code = "budget_exhausted"
	case errors.Is(err, agents.ErrApprovalDecided):
		code = "approval_decided"
	case errors.Is(err, agents.ErrApprovalNotFound):
		code = "approval_not_found"
	}
	raw, _ := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]interface{}{
			"content":           []map[string]string{{"type": "text", "text": "The approval could not be applied: " + code}},
			"structuredContent": map[string]interface{}{"status": "approval_failed", "code": code},
			"isError":           true,
		},
	})
	return raw
}

func isToolCall(body []byte) bool {
	var call struct {
		Method string `json:"method"`
	}
	return json.Unmarshal(body, &call) == nil && call.Method == "tools/call"
}

// elicitationAnswer detects the client's reply to an elicitation request.
func elicitationAnswer(body []byte) (string, agentmcp.ElicitationResponse, bool) {
	var message struct {
		ID     string `json:"id"`
		Result *struct {
			Action  string          `json:"action"`
			Content json.RawMessage `json:"content"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &message) != nil || message.Result == nil || message.ID == "" {
		return "", agentmcp.ElicitationResponse{}, false
	}
	return message.ID, agentmcp.ElicitationResponse{Action: message.Result.Action, Content: message.Result.Content}, true
}

func recordToolCall(ctx context.Context, queries *repository.Queries, connectionID uuid.UUID, name, outcome string, duration time.Duration, throttled bool) {
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return
	}
	_ = queries.InsertAgentToolCall(ctx, repository.InsertAgentToolCallParams{
		ID:           id,
		ConnectionID: connectionID,
		ToolName:     name,
		Outcome:      outcome,
		DurationMs:   int32(duration.Milliseconds()),
		Throttled:    throttled,
	})
}

func handle(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	session, err := agentmcp.ResolveBearer(r.Context(), queries, r.Header.Get("Authorization"))
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+env.Env.OAuthServerIssuerUrl+`/.well-known/oauth-protected-resource"`)
		httpx.SendStatus(w, http.StatusUnauthorized)
		return nil
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	if id, answer, ok := elicitationAnswer(body); ok {
		elicitations.Resolve(r.Context(), queries, id, session.ConnectionID, answer)
		httpx.SendStatus(w, http.StatusAccepted)
		return nil
	}

	if token := r.Header.Get("Mcp-Session-Id"); token != "" {
		if capabilities, ok := agentmcp.ParseSession(env.Env.McpSessionSecret, token); ok {
			session.Capabilities = capabilities
		}
	}
	capabilities, isInitialize := initializeCapabilities(body)
	if isInitialize && env.Env.McpSessionSecret != "" {
		w.Header().Set("Mcp-Session-Id", agentmcp.SignSession(env.Env.McpSessionSecret, capabilities))
	}

	start := time.Now()

	limiter := ratelimit.Limiter{
		Queries:   queries,
		PerMinute: float64(env.Env.AgentRateLimitPerMinute),
		Burst:     float64(env.Env.AgentRateLimitBurst),
	}
	allowed, err := limiter.Allow(r.Context(), session.Actor.UserID, session.Actor.WorkspaceID)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !allowed {
		recordToolCall(r.Context(), queries, session.ConnectionID, toolName(body), "throttled", time.Since(start), true)
		w.Header().Set("Retry-After", "60")
		httpx.SendStatus(w, http.StatusTooManyRequests)
		return nil
	}

	_ = queries.TouchAgentConnection(r.Context(), session.ConnectionID)

	server := agentmcp.Server{Registry: agents.DefaultRegistry(), Queries: queries}
	if session.Capabilities.Elicitation && isToolCall(body) {
		return streamToolCall(w, r, server, session, body)
	}

	response := server.Handle(r.Context(), session, body)
	outcome := "ok"
	if bytes.Contains(response, []byte(`"error"`)) {
		outcome = "error"
	}
	recordToolCall(r.Context(), queries, session.ConnectionID, toolName(body), outcome, time.Since(start), false)
	if len(response) == 0 {
		httpx.SendStatus(w, http.StatusAccepted)
		return nil
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(response)
	return nil
}

// streamToolCall keeps the HTTP response open as SSE so the server can ask the user to approve a proposed write inline.
func streamToolCall(w http.ResponseWriter, r *http.Request, server agentmcp.Server, session agentmcp.Session, body []byte) error {
	response := server.Handle(r.Context(), session, body)

	var parsed struct {
		Result struct {
			StructuredContent struct {
				ApprovalID string `json:"approvalId"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	_ = json.Unmarshal(response, &parsed)
	approvalID := parsed.Result.StructuredContent.ApprovalID
	if approvalID == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(response)
		return nil
	}

	var envelope struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(body, &envelope)
	requestID := envelope.ID

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher := http.NewResponseController(w)
	// show what is being approved: an empty "Approve?" prompt gives the person (or auto-accepting client) nothing to judge
	message := "Approve this agent action?"
	var call struct {
		Params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &call) == nil && call.Params.Name != "" {
		message = "Approve agent action " + call.Params.Name + "?"
		if len(call.Params.Arguments) > 0 {
			args := string(call.Params.Arguments)
			if len(args) > 500 {
				args = args[:500] + "…"
			}
			message += " Input: " + args
		}
	}
	request := agentmcp.ElicitationRequest{
		ID:      newElicitationID(),
		Message: message,
		Schema:  json.RawMessage(`{"type":"object","properties":{}}`),
	}
	answer, err := elicitations.Ask(r.Context(), server.Queries, session.ConnectionID, func(req agentmcp.ElicitationRequest) error {
		raw, _ := json.Marshal(map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"method":  "elicitation/create",
			"params": map[string]interface{}{
				"message":         req.Message,
				"requestedSchema": json.RawMessage(req.Schema),
			},
		})
		if _, err := fmt.Fprintf(w, "event: message\ndata: %s\n\n", raw); err != nil {
			return err
		}
		return flusher.Flush()
	}, request, 2*time.Minute)

	final := response
	if err == nil {
		if approvalUUID, parseErr := uuid.Parse(approvalID); parseErr == nil {
			switch answer.Action {
			case "accept":
				if _, decideErr := agents.ApproveAndResume(context.Background(), server.Queries, approvalUUID, session.Actor.UserID, "approved inline"); decideErr == nil {
					final = toolText(requestID, "Approved. The action is running; poll approvals.status for the outcome.", false)
				} else {
					final = approvalFailure(requestID, decideErr)
				}
			case "decline":
				if rejectErr := agents.RejectApproval(context.Background(), server.Queries, approvalUUID, session.Actor.UserID, "declined inline"); rejectErr == nil {
					final = toolText(requestID, "Declined.", false)
				} else {
					final = approvalFailure(requestID, rejectErr)
				}
			}
		}
	}

	_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", final)
	_ = flusher.Flush()
	return nil
}
