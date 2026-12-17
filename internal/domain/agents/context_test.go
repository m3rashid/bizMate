package agents

import (
	"strings"
	"testing"

	agentruntime "bizMate/internal/domain/agents/runtime"
)

func BenchmarkTrimHistory(b *testing.B) {
	history := []agentruntime.Message{{Role: agentruntime.RoleUser, Content: "original prompt"}}
	for i := 0; i < 200; i++ {
		history = append(history,
			agentruntime.Message{Role: agentruntime.RoleAssistant, Content: strings.Repeat("a", 200), ToolCalls: []agentruntime.ToolCall{{ID: "1", Name: "tasks.list"}}},
			agentruntime.Message{Role: agentruntime.RoleTool, Content: strings.Repeat("x", 2000), ToolCallID: "1", ToolName: "tasks.list"},
		)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = trimHistory("system", history, 4000, 512)
	}
}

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

func TestClampHistoryEnforcesHardCap(t *testing.T) {
	history := []agentruntime.Message{
		{Role: agentruntime.RoleUser, Content: strings.Repeat("p", 4000)},
		{Role: agentruntime.RoleAssistant, Content: "calling", ToolCalls: []agentruntime.ToolCall{{ID: "1", Name: "tasks.list"}}},
		{Role: agentruntime.RoleTool, Content: strings.Repeat("x", 40000), ToolCallID: "1", ToolName: "tasks.list"},
	}

	clamped := clampHistory("system", history, 1000, 100)
	if got := estimateTokens("system", clamped, 100); got > 1000 {
		t.Fatalf("estimate %d still over the cap: %+v", got, clamped)
	}
}
