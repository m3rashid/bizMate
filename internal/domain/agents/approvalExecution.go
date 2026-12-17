package agents

import (
	"context"
	"encoding/json"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/jobs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ExecuteApprovedAction runs one human-approved action; idempotent since the claim only succeeds from approved state.
func ExecuteApprovedAction(ctx context.Context, queries *repository.Queries, actionID uuid.UUID) {
	persistCtx := context.WithoutCancel(ctx)

	action, err := queries.ClaimAgentAction(ctx, actionID)
	if err != nil {
		return // already handled, rejected or not approved
	}

	fail := func(code string) {
		_, _ = queries.SetAgentActionStatus(persistCtx, repository.SetAgentActionStatusParams{
			ID:         action.ID,
			Status:     "failed",
			ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Status_2:   "executing",
		})
		_, _ = queries.UpdateAgentRunStatus(persistCtx, repository.UpdateAgentRunStatusParams{
			ID:        action.RunID,
			Status:    "failed",
			ErrorCode: &code,
			Status_2:  "running",
		})
	}

	run, err := queries.GetAgentRun(ctx, action.RunID)
	if err != nil {
		fail("run_not_found")
		return
	}
	claimedRun, err := queries.ClaimAgentRunForResume(ctx, run.ID)
	if err != nil {
		// the run was canceled while the approval was pending: fail the action so nothing is left approved against a dead run
		_, _ = queries.SetAgentActionStatus(persistCtx, repository.SetAgentActionStatusParams{
			ID:         action.ID,
			Status:     "failed",
			ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Status_2:   "executing",
		})
		return
	}
	run = claimedRun

	// the budget can exhaust between the decision and the execution
	if exhausted, budgetErr := BudgetExhausted(ctx, queries, run); budgetErr != nil || exhausted {
		code := "budget_exhausted"
		if budgetErr != nil {
			code = "budget_check_failed"
		}
		fail(code)
		return
	}

	registry := DefaultRegistry()
	env := ActorEnv(queries, run)
	env.ActionID = action.ID
	env.ObjectID = action.ObjectID

	result, err := registry.Invoke(ctx, env, action.ToolName, action.Input)
	if err != nil {
		fail("tool_failed")
		return
	}

	stampUndoVersion(ctx, queries, run, action)
	_, _ = queries.SetAgentActionStatus(persistCtx, repository.SetAgentActionStatusParams{
		ID:         action.ID,
		Status:     "done",
		ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Status_2:   "executing",
	})

	store := RunStore{Queries: queries}
	_, _ = store.AppendEvent(persistCtx, run.ID, "tool.result", map[string]interface{}{"tool": action.ToolName, "result": result.Content})
	_, _ = store.AppendEvent(persistCtx, run.ID, "run.completed", map[string]interface{}{"steps": 1, "toolCalls": 1})
	_, _ = queries.UpdateAgentRunStatus(persistCtx, repository.UpdateAgentRunStatusParams{
		ID:       run.ID,
		Status:   "success",
		Status_2: "running",
	})

	go jobs.LogInfo(repository.AgentEventActionExecuted, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(),
	})
}

// stampUndoVersion records the version so undo refuses changes and restarts the 24h window (approvals wait days).
func stampUndoVersion(ctx context.Context, queries *repository.Queries, run repository.AgentRun, action repository.AgentAction) {
	if action.UndoPayload == nil {
		return
	}
	var payload undoPayload
	if json.Unmarshal(action.UndoPayload, &payload) != nil || payload.ObjectType != string(repository.TaskObjectType) {
		return
	}
	task, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: payload.ObjectID, WorkspaceID: run.WorkspaceID})
	if err != nil {
		return
	}
	version := task.UpdatedAt.Time
	payload.Version = &version
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = queries.SetAgentActionUndoPayload(ctx, repository.SetAgentActionUndoPayloadParams{
		ID:            action.ID,
		UndoPayload:   raw,
		UndoExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(undoWindow), Valid: true},
	})
}

const undoWindow = 24 * time.Hour
