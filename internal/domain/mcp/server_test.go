package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"bizMate/internal/domain/agents"
	"bizMate/internal/services/permissions"
)

func noopHandler(context.Context, agents.ToolEnv, json.RawMessage) (agents.ToolResult, error) {
	return agents.ToolResult{}, nil
}

func testRegistry() *agents.Registry {
	return agents.NewRegistry(
		agents.Tool{Name: "read.tool", InputSchema: json.RawMessage(`{"type":"object"}`), MCPTier: agents.MCPTierRead, Handler: noopHandler},
		agents.Tool{Name: "act.tool", InputSchema: json.RawMessage(`{"type":"object"}`), MCPTier: agents.MCPTierAct, Handler: noopHandler},
	)
}

func decodeResponse(t *testing.T, raw []byte) rpcResponse {
	t.Helper()
	if raw == nil {
		t.Fatal("expected a response")
	}
	var response rpcResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatalf("response is not json: %v", err)
	}
	return response
}

func call(t *testing.T, server Server, session Session, body string) rpcResponse {
	t.Helper()
	return decodeResponse(t, server.Handle(context.Background(), session, []byte(body)))
}

func TestInitialize(t *testing.T) {
	server := Server{Registry: testRegistry()}
	response := call(t, server, Session{}, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	result, ok := response.Result.(map[string]interface{})
	if !ok || result["protocolVersion"] != ProtocolVersion {
		t.Fatalf("unexpected initialize result: %+v", response.Result)
	}
	if response.Error != nil {
		t.Fatalf("initialize error: %+v", response.Error)
	}
}

func TestNotificationHasNoResponse(t *testing.T) {
	server := Server{Registry: testRegistry()}
	if raw := server.Handle(context.Background(), Session{}, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); raw != nil {
		t.Fatalf("notification returned %s", raw)
	}
}

func TestParseError(t *testing.T) {
	server := Server{Registry: testRegistry()}
	response := call(t, server, Session{}, `not json`)
	if response.Error == nil || response.Error.Code != ParseError {
		t.Fatalf("error = %+v, want parse error", response.Error)
	}
}

func TestInvalidRequest(t *testing.T) {
	server := Server{Registry: testRegistry()}
	response := call(t, server, Session{}, `{"jsonrpc":"1.0","id":1,"method":"ping"}`)
	if response.Error == nil || response.Error.Code != InvalidRequest {
		t.Fatalf("error = %+v, want invalid request", response.Error)
	}
}

func TestMethodNotFound(t *testing.T) {
	server := Server{Registry: testRegistry()}
	response := call(t, server, Session{}, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`)
	if response.Error == nil || response.Error.Code != MethodNotFound {
		t.Fatalf("error = %+v, want method not found", response.Error)
	}
}

func TestPing(t *testing.T) {
	server := Server{Registry: testRegistry()}
	response := call(t, server, Session{}, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if response.Error != nil {
		t.Fatalf("ping error: %+v", response.Error)
	}
}

func TestToolsListRespectsTierAndPermission(t *testing.T) {
	server := Server{
		Registry: testRegistry(),
		Check:    func(_ context.Context, _ permissions.Actor, tool agents.Tool) bool { return tool.Name != "read.tool" },
	}
	response := call(t, server, Session{Tier: agents.MCPTierAct}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	result := response.Result.(map[string]interface{})
	tools := result["tools"].([]interface{})
	if len(tools) != 1 || tools[0].(map[string]interface{})["name"] != "act.tool" {
		t.Fatalf("tools = %+v, want only act.tool", tools)
	}

	// at the read tier the act tool is never even considered
	response = call(t, server, Session{Tier: agents.MCPTierRead}, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	result = response.Result.(map[string]interface{})
	if got := result["tools"].([]interface{}); len(got) != 0 {
		t.Fatalf("read tier tools = %+v, want none", got)
	}
}

func TestToolsCallRejectsUnknownAndWrongTier(t *testing.T) {
	server := Server{Registry: testRegistry()}

	response := call(t, server, Session{Tier: agents.MCPTierAct}, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	if response.Error == nil || response.Error.Code != InvalidParams {
		t.Fatalf("unknown tool error = %+v", response.Error)
	}

	response = call(t, server, Session{Tier: agents.MCPTierRead}, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"act.tool","arguments":{}}}`)
	if response.Error == nil || response.Error.Code != InvalidParams {
		t.Fatalf("tier error = %+v", response.Error)
	}
}
