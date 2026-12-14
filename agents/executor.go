package agents

import (
	"context"
	"errors"
	"strings"

	agentruntime "bizMate/agents/runtime"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
)

// DefaultRegistry is the v1 capability set: read tools only.
func DefaultRegistry() *Registry {
	return NewRegistry(ReadTools()...)
}

func newProvider() (agentruntime.Provider, string, error) {
	model := strings.TrimSpace(utils.Env.AgentModel)
	if model == "" {
		return nil, "", errors.New("agent model is not configured")
	}

	switch utils.Env.AgentModelProvider {
	case "anthropic":
		if utils.Env.AgentApiKey == "" {
			return nil, "", errors.New("agent api key is not configured")
		}
		return agentruntime.NewAnthropic(utils.Env.AgentApiKey), model, nil
	default:
		return agentruntime.NewOpenAICompatible(utils.Env.AgentBaseUrl, utils.Env.AgentApiKey), model, nil
	}
}

func loopEventType(kind string) string {
	switch kind {
	case LoopEventTextDelta:
		return "text.delta"
	case LoopEventToolCall:
		return "tool.call"
	case LoopEventToolResult:
		return "tool.result"
	case LoopEventUsage:
		return "usage"
	case LoopEventDone:
		return "done"
	default:
		return kind
	}
}

// ExecuteRun claims a queued run, drives the loop and persists every state
// change. It is safe to call twice: the second claim is a no-op.
func ExecuteRun(ctx context.Context, queries *repository.Queries, runID uuid.UUID) {
	store := RunStore{Queries: queries}

	run, ok, err := store.Claim(ctx, runID)
	if err != nil || !ok {
		return
	}

	// terminal writes must survive a canceled run context
	persistCtx := context.WithoutCancel(ctx)

	fail := func(code string) {
		_, _ = store.Transition(persistCtx, runID, "running", "failed", &code)
		_, _ = store.AppendEvent(persistCtx, runID, "run.failed", map[string]string{"code": code})
	}

	agentRow, err := queries.GetAgentById(ctx, run.AgentID)
	if err != nil {
		fail("agent_not_found")
		return
	}
	if agentRow.Status != "active" {
		fail("agent_inactive")
		return
	}

	provider, model, err := newProvider()
	if err != nil {
		fail("provider_not_configured")
		return
	}

	registry := DefaultRegistry()
	loop := NewLoop(provider, registry, registry, LoopConfig{
		Model:        model,
		MaxSteps:     utils.Env.AgentMaxSteps,
		MaxToolCalls: utils.Env.AgentMaxToolCalls,
	})

	env := ToolEnv{
		Actor: permissionservice.Actor{
			UserID:      run.OwnerID,
			WorkspaceID: run.WorkspaceID,
			AgentID:     &run.AgentID,
		},
		RunID:   run.ID,
		Queries: queries,
	}

	emit := func(event LoopEvent) {
		payload := map[string]interface{}{"kind": event.Kind}
		if event.Text != "" {
			payload["text"] = event.Text
		}
		if event.ToolName != "" {
			payload["tool"] = event.ToolName
		}
		if event.ToolCallID != "" {
			payload["toolCallId"] = event.ToolCallID
		}
		if event.Result != nil {
			payload["result"] = event.Result.Content
		}
		if event.Denied {
			payload["denied"] = true
		}
		if event.Usage != nil {
			payload["usage"] = event.Usage
		}
		_, _ = store.AppendEvent(persistCtx, runID, loopEventType(event.Kind), payload)
	}

	_, _ = store.AppendEvent(persistCtx, runID, "run.started", map[string]string{"model": model})

	result, err := loop.Run(
		ctx,
		env,
		agentSystemPrompt(),
		[]agentruntime.Message{{Role: agentruntime.RoleUser, Content: run.Prompt}},
		emit,
	)
	if err != nil {
		code := "run_failed"
		switch {
		case errors.Is(err, context.Canceled):
			code = "canceled"
			_, _ = store.Transition(persistCtx, runID, "running", "canceled", nil)
			_, _ = store.AppendEvent(persistCtx, runID, "run.canceled", nil)
		case errors.Is(err, ErrStepLimit):
			code = "step_limit"
		case errors.Is(err, ErrToolCallLimit):
			code = "tool_call_limit"
		}
		if code != "canceled" {
			fail(code)
		}
		return
	}

	_, _ = store.Transition(persistCtx, runID, "running", "success", nil)
	_, _ = store.AppendEvent(persistCtx, runID, "run.completed", map[string]interface{}{
		"steps":     result.Steps,
		"toolCalls": result.ToolCalls,
		"usage":     result.Usage,
	})
}
