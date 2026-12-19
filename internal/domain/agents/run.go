package agents

import (
	"context"
	"errors"
	"log"
	"time"

	"bizMate/internal/data/repository"
	agentruntime "bizMate/internal/domain/agents/runtime"
	envpkg "bizMate/internal/platform/env"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/services/credits"
	permissionservice "bizMate/internal/services/permissions"
	"bizMate/internal/services/ratelimit"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func loopEventType(kind string) string {
	switch kind {
	case LoopEventTextDelta:
		return "text.delta"
	case LoopEventToolCall:
		return "tool.proposed"
	case LoopEventToolResult:
		return "tool.result"
	case LoopEventUsage:
		return "usage"
	case LoopEventDone:
		return "done"
	case "step_started":
		return "step.started"
	default:
		return kind
	}
}

const runTimeout = 10 * time.Minute

// ExecuteRun claims a queued run, drives the loop and persists state; safe to call twice, the second claim is a no-op.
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
		go jobs.LogInfo(repository.AgentEventRunFailed, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": runID.String(), "error_code": code,
		})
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
	// the workspace policy is the real gate: a queued run must not call the model after an admin disabled agents
	policy, err := queries.GetWorkspaceAgentPolicy(ctx, run.WorkspaceID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		fail("agents_disabled")
		return
	}
	if err != nil {
		fail("policy_unavailable")
		return
	}

	provider, model, err := newProvider()
	if err != nil {
		fail("provider_not_configured")
		return
	}

	registry := DefaultRegistry()
	approvalFloor := LoadApprovalFloor(ctx, queries, run.WorkspaceID)
	invoker := approvalInvoker{registry: registry, queries: queries, run: run, agent: agentRow, approvalFloor: approvalFloor}
	loop := NewLoop(provider, invoker, registry, LoopConfig{
		Model:            model,
		MaxSteps:         envpkg.Env.AgentMaxSteps,
		MaxToolCalls:     envpkg.Env.AgentMaxToolCalls,
		MaxContextTokens: envpkg.Env.AgentMaxContextTokens,
	})
	if envpkg.Env.AgentMeteringEnabled {
		loop.Meter = NewCreditMeter(queries, run.WorkspaceID, run.OwnerID, run.ID, uuid.Nil, run.Trigger == "schedule")
	}
	rateLimiter := ratelimit.Limiter{
		Queries:   queries,
		PerMinute: float64(envpkg.Env.AgentRateLimitPerMinute),
		Burst:     float64(envpkg.Env.AgentRateLimitBurst),
	}
	loop.Limiter = func(ctx context.Context) (bool, error) {
		return rateLimiter.Allow(ctx, run.OwnerID, run.WorkspaceID)
	}
	loop.Stopped = func(ctx context.Context) bool {
		current, err := queries.GetAgentRun(ctx, run.ID)
		if err == nil && current.Status == "canceled" {
			return true
		}
		currentAgent, err := queries.GetAgentById(ctx, run.AgentID)
		return err == nil && currentAgent.Status != "active"
	}

	env := ToolEnv{
		Actor: permissionservice.Actor{
			UserID:      run.OwnerID,
			WorkspaceID: run.WorkspaceID,
			AgentID:     &run.AgentID,
		},
		RunID:   run.ID,
		Queries: queries,
	}

	budget := budgetWatcher{queries: queries, store: store, run: run, persistCtx: persistCtx}

	// streamed text is coalesced (per-token inserts would bottleneck Postgres); other events flush the buffer to keep order
	textBuffer := textDeltaBuffer{threshold: textFlushThreshold}
	flushText := func() {
		text := textBuffer.take()
		if text == "" {
			return
		}
		_, _ = store.AppendEvent(persistCtx, runID, loopEventType(LoopEventTextDelta), map[string]interface{}{
			"kind": LoopEventTextDelta, "text": text,
		})
	}

	emit := func(event LoopEvent) {
		if event.Kind == LoopEventTextDelta {
			if _, ready := textBuffer.add(event.Text); ready {
				flushText()
			}
			return
		}
		flushText()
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
			if event.Result.Link != "" {
				payload["link"] = event.Result.Link
			}
		}
		if event.Denied {
			payload["denied"] = true
		}
		if event.Usage != nil {
			payload["usage"] = event.Usage
			budget.warn(ctx)
		}
		_, _ = store.AppendEvent(persistCtx, runID, loopEventType(event.Kind), payload)
	}

	_, _ = store.AppendEvent(persistCtx, runID, "run.started", map[string]string{"model": model})
	go jobs.LogInfo(repository.AgentEventRunStarted, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": runID.String(),
	})

	timeout := envpkg.Env.AgentRunTimeout
	if timeout <= 0 {
		timeout = runTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result, err := loop.Run(
		runCtx,
		env,
		agentSystemPrompt(),
		[]agentruntime.Message{{Role: agentruntime.RoleUser, Content: run.Prompt}},
		emit,
	)
	flushText()
	if err != nil {
		// the proposal already moved the run to waiting_approval
		if errors.Is(err, ErrApprovalRequired) {
			return
		}
		code := "run_failed"
		switch {
		case errors.Is(err, credits.ErrBudgetExhausted):
			code = "budget_exhausted"
		case errors.Is(err, ErrRateLimited):
			code = "rate_limited"
		case errors.Is(err, context.DeadlineExceeded):
			code = "timeout"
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
			// log the cause, never the prompt
			log.Println("agent: run failed:", code, err)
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
	go jobs.LogInfo(repository.AgentEventRunCompleted, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": runID.String(),
	})
}

func ActorEnv(queries *repository.Queries, run repository.AgentRun) ToolEnv {
	return ToolEnv{
		Actor: permissionservice.Actor{
			UserID:      run.OwnerID,
			WorkspaceID: run.WorkspaceID,
			AgentID:     &run.AgentID,
		},
		RunID:   run.ID,
		Queries: queries,
	}
}
