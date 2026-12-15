// Package mcp is the Model Context Protocol server for BizMate: JSON-RPC over
// HTTP, authenticated with OAuth bearer tokens. It is Fiber-free.
package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"bizMate/agents"
	"bizMate/repository"
	"bizMate/services/permissions"

	"github.com/google/uuid"
)

const (
	ParseError     = -32700
	InvalidRequest = -32600
	MethodNotFound = -32601
	InvalidParams  = -32602
	InternalError  = -32603

	ProtocolVersion = "2025-06-18"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Session is the authenticated caller resolved from a bearer token.
type Session struct {
	Actor        permissions.Actor
	Scopes       []string
	Tier         agents.MCPTier
	ConnectionID uuid.UUID
	Capabilities Capabilities
}

type Server struct {
	Registry *agents.Registry
	Queries  *repository.Queries
	// Check is an optional permission seam for tests; production uses CanActor.
	Check func(ctx context.Context, actor permissions.Actor, tool agents.Tool) bool
}

func (s Server) allowed(ctx context.Context, session Session, tool agents.Tool) bool {
	if s.Check != nil {
		return s.Check(ctx, session.Actor, tool)
	}
	reason, err := permissions.CanActor(ctx, session.Actor, tool.ObjectType, uuid.Nil, tool.Level)
	return err == nil && reason == permissions.ReasonAllowed
}

func okResponse(id json.RawMessage, result interface{}) []byte {
	raw, _ := json.Marshal(rpcResponse{JSONRPC: "2.0", ID: id, Result: result})
	return raw
}

func errorResponse(id json.RawMessage, code int, message string) []byte {
	raw, _ := json.Marshal(rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}})
	return raw
}

// domainError keeps the stable machine code in data while the message stays human.
func domainError(id json.RawMessage, reason string) []byte {
	raw, _ := json.Marshal(rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{
		Code:    InvalidParams,
		Message: reason,
		Data:    map[string]string{"code": reason},
	}})
	return raw
}

func tierRank(tier agents.MCPTier) int {
	switch tier {
	case agents.MCPTierRead:
		return 1
	case agents.MCPTierDraft:
		return 2
	case agents.MCPTierAct:
		return 3
	default:
		return 0
	}
}

// Handle processes one JSON-RPC message. A notification (no id) returns nil:
// HTTP 202 with no body.
func (s Server) Handle(ctx context.Context, session Session, body []byte) []byte {
	var request rpcRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return errorResponse(nil, ParseError, "parse error")
	}
	if request.JSONRPC != "2.0" || request.Method == "" {
		return errorResponse(request.ID, InvalidRequest, "invalid request")
	}
	if len(request.ID) == 0 {
		return nil
	}

	switch request.Method {
	case "initialize":
		return okResponse(request.ID, map[string]interface{}{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
			"serverInfo":      map[string]string{"name": "bizmate", "version": "1.0.0"},
		})
	case "ping":
		return okResponse(request.ID, map[string]interface{}{})
	case "tools/list":
		return s.listTools(ctx, session, request.ID)
	case "tools/call":
		return s.callTool(ctx, session, request.ID, request.Params)
	default:
		return errorResponse(request.ID, MethodNotFound, "method not found")
	}
}

func (s Server) listTools(ctx context.Context, session Session, id json.RawMessage) []byte {
	tools := []map[string]interface{}{}
	maxTier := session.Tier
	if maxTier == agents.MCPTierDraft {
		// a draft scope may propose act-tier writes (they never execute), so
		// they are listed; there are no draft-only tools in v1
		maxTier = agents.MCPTierAct
	}
	for _, tool := range s.Registry.ForMCP(maxTier) {
		if !s.allowed(ctx, session, tool) {
			continue
		}
		tools = append(tools, map[string]interface{}{
			"name":        tool.Name,
			"description": tool.Description,
			"inputSchema": json.RawMessage(tool.InputSchema),
		})
	}
	return okResponse(id, map[string]interface{}{"tools": tools})
}

func (s Server) callTool(ctx context.Context, session Session, id json.RawMessage, params json.RawMessage) []byte {
	var input struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &input); err != nil || input.Name == "" {
		return errorResponse(id, InvalidParams, "invalid params")
	}

	tool, ok := s.Registry.Get(input.Name)
	if !ok || tool.MCPTier == agents.MCPTierNone {
		return errorResponse(id, InvalidParams, "unknown tool")
	}
	draftCall := session.Tier == agents.MCPTierDraft
	if tierRank(tool.MCPTier) > tierRank(session.Tier) && !(draftCall && tool.MCPTier == agents.MCPTierAct) {
		return errorResponse(id, InvalidParams, "the granted scopes do not allow this tool")
	}

	env := agents.ToolEnv{Actor: session.Actor, Queries: s.Queries}
	if tool.Risk != agents.RiskRead {
		// a draft scope may only propose; an act scope executes low-risk
		// in-scope writes when the agent's policy allows and the object is
		// not on the workspace approval floor
		propose := draftCall
		if !propose {
			agentRow, err := s.Queries.GetAgentById(ctx, *session.Actor.AgentID)
			if err != nil {
				propose = true
			} else {
				propose = agents.NeedsHumanApproval(tool, agentRow.ApprovalPolicy, agents.LoadApprovalFloor(ctx, s.Queries, session.Actor.WorkspaceID))
			}
		}
		if propose {
			approvalID, runID, err := agents.ProposeExternalAction(ctx, s.Queries, session.Actor, tool, input.Arguments)
			if err != nil {
				var denied *agents.DeniedError
				if errors.As(err, &denied) {
					return domainError(id, string(denied.Reason))
				}
				return errorResponse(id, InternalError, "could not propose the action")
			}
			return okResponse(id, map[string]interface{}{
				"content": []map[string]string{{"type": "text", "text": "Approval required. The workspace owner must approve this action."}},
				"structuredContent": map[string]interface{}{
					"status":     "approval_required",
					"approvalId": approvalID.String(),
					"runId":      runID.String(),
					"pollTool":   "approvals.status",
				},
				"isError": false,
			})
		}
		// creates need the id before execution so undo can find the object
		if tool.Undo == agents.UndoDelete {
			objectID, err := uuid.NewV7()
			if err != nil {
				return errorResponse(id, InternalError, "could not run the tool")
			}
			env.ObjectID = objectID
		}
	}

	result, err := s.Registry.Invoke(ctx, env, input.Name, input.Arguments)
	if err != nil {
		var denied *agents.DeniedError
		if errors.As(err, &denied) {
			return domainError(id, string(denied.Reason))
		}
		return errorResponse(id, InternalError, "tool failed")
	}

	return okResponse(id, map[string]interface{}{
		"content":           []map[string]string{{"type": "text", "text": result.Content}},
		"structuredContent": result.Data,
		"isError":           false,
	})
}
