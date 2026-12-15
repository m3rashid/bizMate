package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"bizMate/agents"
	agentmcp "bizMate/mcp"
	"bizMate/repository"
	"bizMate/services/ratelimit"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

var elicitations = agentmcp.NewElicitationBroker()

// newElicitationID is a test seam: the SSE test must know the id before the
// stream starts, since Fiber buffers the response until the handler returns.
var newElicitationID = uuid.NewString

func Setup(app *fiber.App) {
	app.Post("/mcp", handle)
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

func recordToolCall(ctx *fiber.Ctx, queries *repository.Queries, connectionID uuid.UUID, name, outcome string, duration time.Duration, throttled bool) {
	id, err := utils.GenerateUuidV7()
	if err != nil {
		return
	}
	_ = queries.InsertAgentToolCall(ctx.Context(), repository.InsertAgentToolCallParams{
		ID:           id,
		ConnectionID: connectionID,
		ToolName:     name,
		Outcome:      outcome,
		DurationMs:   int32(duration.Milliseconds()),
		Throttled:    throttled,
	})
}

func handle(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	session, err := agentmcp.ResolveBearer(ctx.Context(), queries, ctx.Get("Authorization"))
	if err != nil {
		ctx.Set("WWW-Authenticate", `Bearer resource_metadata="`+utils.Env.OAuthServerIssuerUrl+`/.well-known/oauth-protected-resource"`)
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	if id, answer, ok := elicitationAnswer(ctx.Body()); ok {
		elicitations.Resolve(ctx.Context(), queries, id, answer)
		return ctx.SendStatus(fiber.StatusAccepted)
	}

	if token := ctx.Get("Mcp-Session-Id"); token != "" {
		if capabilities, ok := agentmcp.ParseSession(utils.Env.McpSessionSecret, token); ok {
			session.Capabilities = capabilities
		}
	}
	capabilities, isInitialize := initializeCapabilities(ctx.Body())
	if isInitialize && utils.Env.McpSessionSecret != "" {
		ctx.Set("Mcp-Session-Id", agentmcp.SignSession(utils.Env.McpSessionSecret, capabilities))
	}

	start := time.Now()

	limiter := ratelimit.Limiter{
		Queries:   queries,
		PerMinute: float64(utils.Env.AgentRateLimitPerMinute),
		Burst:     float64(utils.Env.AgentRateLimitBurst),
	}
	allowed, err := limiter.Allow(ctx.Context(), session.Actor.UserID, session.Actor.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !allowed {
		recordToolCall(ctx, queries, session.ConnectionID, toolName(ctx.Body()), "throttled", time.Since(start), true)
		ctx.Set("Retry-After", "60")
		return ctx.SendStatus(fiber.StatusTooManyRequests)
	}

	_ = queries.TouchAgentConnection(ctx.Context(), session.ConnectionID)

	server := agentmcp.Server{Registry: agents.DefaultRegistry(), Queries: queries}
	if session.Capabilities.Elicitation && isToolCall(ctx.Body()) {
		return streamToolCall(ctx, server, session, ctx.Body())
	}

	response := server.Handle(ctx.Context(), session, ctx.Body())
	outcome := "ok"
	if bytes.Contains(response, []byte(`"error"`)) {
		outcome = "error"
	}
	recordToolCall(ctx, queries, session.ConnectionID, toolName(ctx.Body()), outcome, time.Since(start), false)
	if len(response) == 0 {
		return ctx.SendStatus(fiber.StatusAccepted)
	}

	ctx.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return ctx.Status(fiber.StatusOK).Send(response)
}

// streamToolCall keeps the HTTP response open as an SSE stream so the server
// can ask the client's user to approve a proposed write inline.
func streamToolCall(ctx *fiber.Ctx, server agentmcp.Server, session agentmcp.Session, body []byte) error {
	response := server.Handle(ctx.Context(), session, body)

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
		ctx.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		return ctx.Status(fiber.StatusOK).Send(response)
	}

	var envelope struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(body, &envelope)
	requestID := envelope.ID

	ctx.Set("Content-Type", "text/event-stream")
	ctx.Set("Cache-Control", "no-cache")
	ctx.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		request := agentmcp.ElicitationRequest{
			ID:      newElicitationID(),
			Message: "Approve this agent action?",
			Schema:  json.RawMessage(`{"type":"object","properties":{}}`),
		}
		answer, err := elicitations.Ask(context.Background(), server.Queries, func(req agentmcp.ElicitationRequest) error {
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
			return w.Flush()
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
		_ = w.Flush()
	})
	return nil
}
