package mcp

import "testing"

func TestInitializeCapabilities(t *testing.T) {
	capabilities, ok := initializeCapabilities([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{"elicitation":{}}}}`))
	if !ok || !capabilities.Elicitation {
		t.Fatalf("elicitation capabilities = %+v, %v", capabilities, ok)
	}

	capabilities, ok = initializeCapabilities([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`))
	if !ok || capabilities.Elicitation {
		t.Fatalf("plain capabilities = %+v, %v", capabilities, ok)
	}

	if _, ok := initializeCapabilities([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)); ok {
		t.Fatal("tools/list treated as initialize")
	}
}

func TestElicitationAnswer(t *testing.T) {
	id, answer, ok := elicitationAnswer([]byte(`{"jsonrpc":"2.0","id":"req-1","result":{"action":"accept","content":{"ok":true}}}`))
	if !ok || id != "req-1" || answer.Action != "accept" {
		t.Fatalf("answer = %q %+v %v", id, answer, ok)
	}

	if _, _, ok := elicitationAnswer([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`)); ok {
		t.Fatal("a request was treated as an answer")
	}
}

func TestToolName(t *testing.T) {
	if got := toolName([]byte(`{"method":"tools/call","params":{"name":"tasks.list"}}`)); got != "tasks.list" {
		t.Fatalf("tool name = %q", got)
	}
	if got := toolName([]byte(`{"method":"initialize"}`)); got != "initialize" {
		t.Fatalf("method fallback = %q", got)
	}
}
