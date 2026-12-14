package runtime

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func assertEvents(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("event %d = %q, want %q (all: %v)", index, got[index], want[index], got)
		}
	}
}

func collectEvents(t *testing.T, provider Provider, req Request) []string {
	t.Helper()
	events, err := provider.Stream(context.Background(), req)
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}

	out := []string{}
	for event := range events {
		switch event.Kind {
		case EventTextDelta:
			out = append(out, "text:"+event.Text)
		case EventToolCall:
			out = append(out, "tool:"+event.ToolCall.Name+":"+string(event.ToolCall.Arguments))
		case EventUsage:
			out = append(out, fmt.Sprintf("usage:%d/%d", event.Usage.InputTokens, event.Usage.OutputTokens))
		case EventDone:
			out = append(out, "done")
		}
	}
	return out
}

func TestOpenAICompatibleConformance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %s, want /chat/completions", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`{"choices":[{"delta":{"content":"Hello"}}]}`,
			`{"choices":[{"delta":{"content":" world"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"get_weather","arguments":""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"Paris\"}"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
		}
		for _, chunk := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", chunk)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := NewOpenAICompatible(server.URL, "test-key")
	got := collectEvents(t, provider, Request{
		Model:    "test-model",
		System:   "be brief",
		Messages: []Message{{Role: RoleUser, Content: "weather in Paris?"}},
		Tools:    []ToolSpec{{Name: "get_weather", Description: "weather", InputSchema: []byte(`{"type":"object"}`)}},
	})

	want := []string{
		"text:Hello",
		"text: world",
		`tool:get_weather:{"city":"Paris"}`,
		"usage:10/5",
		"done",
	}
	assertEvents(t, got, want)
}

func TestAnthropicConformance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("missing api key header")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`{"type":"message_start","message":{"usage":{"input_tokens":10}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" world"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"call_1","name":"get_weather"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"city\":"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"Paris\"}"}}`,
			`{"type":"content_block_stop","index":1}`,
			`{"type":"message_delta","usage":{"output_tokens":5}}`,
			`{"type":"message_stop"}`,
		}
		for _, event := range events {
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", event)
		}
	}))
	defer server.Close()

	provider := NewAnthropic("test-key")
	provider.URL = server.URL
	got := collectEvents(t, provider, Request{
		Model:    "test-model",
		System:   "be brief",
		Messages: []Message{{Role: RoleUser, Content: "weather in Paris?"}},
	})

	want := []string{
		"text:Hello",
		"text: world",
		`tool:get_weather:{"city":"Paris"}`,
		"usage:10/5",
		"done",
	}
	assertEvents(t, got, want)
}

func TestToAnthropicMessagesGroupsToolResults(t *testing.T) {
	messages := toAnthropicMessages([]Message{
		{Role: RoleUser, Content: "do it"},
		{Role: RoleAssistant, Content: "calling", ToolCalls: []ToolCall{{ID: "a", Name: "one", Arguments: []byte(`{}`)}}},
		{Role: RoleTool, Content: "result a", ToolCallID: "a", ToolName: "one"},
		{Role: RoleTool, Content: "result b", ToolCallID: "b", ToolName: "two"},
	})

	if len(messages) != 3 {
		t.Fatalf("got %d messages, want 3 (user, assistant, grouped tool results)", len(messages))
	}
	last := messages[2]
	if last.Role != "user" || len(last.Content) != 2 {
		t.Fatalf("tool results must be one user turn with two blocks, got %+v", last)
	}
	if last.Content[0].Type != "tool_result" || last.Content[1].ToolUseID != "b" {
		t.Fatalf("unexpected tool result blocks: %+v", last.Content)
	}
}

func TestOpenAIRequestBodyKeepsToolCallIDs(t *testing.T) {
	provider := NewOpenAICompatible("", "")
	body := provider.requestBody(Request{
		Model:  "m",
		System: "s",
		Messages: []Message{
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "call_1", Name: "tool", Arguments: []byte(`{"a":1}`)}}},
			{Role: RoleTool, Content: "ok", ToolCallID: "call_1", ToolName: "tool"},
		},
	})

	if body.Messages[0].Role != "system" {
		t.Fatal("system message must come first")
	}
	if body.Messages[1].ToolCalls[0].ID != "call_1" {
		t.Fatal("assistant tool call id lost")
	}
	if body.Messages[2].ToolCallID != "call_1" {
		t.Fatal("tool result id lost")
	}
	if !body.Stream || body.StreamOptions == nil || !body.StreamOptions.IncludeUsage {
		t.Fatal("streaming with usage must be requested")
	}
}
