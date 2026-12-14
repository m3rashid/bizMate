package agents

import (
	"strings"
	"testing"

	agentruntime "bizMate/agents/runtime"
)

func TestTrimHistoryKeepsPromptAndToolPairs(t *testing.T) {
	history := []agentruntime.Message{
		{Role: agentruntime.RoleUser, Content: "original prompt"},
		{Role: agentruntime.RoleAssistant, Content: "calling", ToolCalls: []agentruntime.ToolCall{{ID: "1", Name: "tasks.list"}}},
		{Role: agentruntime.RoleTool, Content: strings.Repeat("x", 4000), ToolCallID: "1", ToolName: "tasks.list"},
		{Role: agentruntime.RoleAssistant, Content: "done"},
		{Role: agentruntime.RoleUser, Content: "follow up"},
	}

	trimmed := trimHistory("system", history, 800, 100)
	if trimmed[0].Content != "original prompt" {
		t.Fatalf("original prompt was dropped: %+v", trimmed)
	}
	if len(trimmed) >= len(history) {
		t.Fatalf("nothing was trimmed: %+v", trimmed)
	}
	for i, message := range trimmed {
		if message.Role == agentruntime.RoleTool && (i == 0 || trimmed[i-1].Role != agentruntime.RoleAssistant) {
			t.Fatalf("tool result kept without its call: %+v", trimmed)
		}
	}
}
