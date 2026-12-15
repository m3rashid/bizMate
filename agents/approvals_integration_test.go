package agents

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

// parkAction creates a waiting_approval run with one pending action and
// approval, the state cancel and pause must resolve.
func parkAction(t *testing.T, env *harness.Env, agentID uuid.UUID) (runID, actionID, approvalID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	runID, actionID, approvalID = uuid.New(), uuid.New(), uuid.New()

	if _, err := env.Pool.Exec(ctx, `insert into agent_runs (id, agent_id, workspace_id, owner_id, trigger, status)
		values ($1, $2, $3, $4, 'manual', 'waiting_approval')`, runID, agentID, env.Workspace.ID, env.User.ID); err != nil {
		t.Fatalf("run: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into agent_actions (id, run_id, object_type, object_id, operation, risk, status, approval_id, tool_name)
		values ($1, $2, 'task', $3, 'create', 'low', 'pending_approval', $4, 'tasks.create')`, actionID, runID, uuid.New(), approvalID); err != nil {
		t.Fatalf("action: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into approval_requests (id, action_id, owner_id) values ($1, $2, $3)`, approvalID, actionID, env.User.ID); err != nil {
		t.Fatalf("approval: %v", err)
	}
	return runID, actionID, approvalID
}

func actionStatus(t *testing.T, env *harness.Env, actionID uuid.UUID) string {
	t.Helper()
	action, err := env.Queries.GetAgentAction(context.Background(), actionID)
	if err != nil {
		t.Fatalf("action: %v", err)
	}
	return action.Status
}

func TestCancelAndPauseResolvePendingActions(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "builtin", Name: "Parked agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}

	runID, actionID, approvalID := parkAction(t, env, agentRow.ID)
	if err := env.Queries.CancelApprovalsForRun(ctx, runID); err != nil {
		t.Fatalf("cancel run approvals: %v", err)
	}
	if got := actionStatus(t, env, actionID); got != "failed" {
		t.Fatalf("action after cancel = %q, want failed", got)
	}
	if approval, err := env.Queries.GetApprovalRequest(ctx, approvalID); err != nil || approval.Status != "canceled" {
		t.Fatalf("approval = %+v, err = %v", approval, err)
	}

	runID, actionID, approvalID = parkAction(t, env, agentRow.ID)
	if err := env.Queries.CancelPendingApprovalsForAgent(ctx, agentRow.ID); err != nil {
		t.Fatalf("cancel agent approvals: %v", err)
	}
	if err := env.Queries.CancelWaitingRunsForAgent(ctx, agentRow.ID); err != nil {
		t.Fatalf("cancel waiting runs: %v", err)
	}
	if got := actionStatus(t, env, actionID); got != "failed" {
		t.Fatalf("action after pause = %q, want failed", got)
	}
	if approval, err := env.Queries.GetApprovalRequest(ctx, approvalID); err != nil || approval.Status != "canceled" {
		t.Fatalf("approval = %+v, err = %v", approval, err)
	}
	run, err := env.Queries.GetAgentRun(ctx, runID)
	if err != nil || run.Status != "canceled" {
		t.Fatalf("run = %+v, err = %v", run, err)
	}
}

// doneAction inserts an executed action carrying the given undo payload.
func doneAction(t *testing.T, env *harness.Env, agentID, runID, taskID uuid.UUID, payload undoPayload) uuid.UUID {
	t.Helper()
	actionID := uuid.New()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	ctx := context.Background()
	if _, err := env.Pool.Exec(ctx, `insert into agent_runs (id, agent_id, workspace_id, owner_id, trigger, status)
		values ($1, $2, $3, $4, 'manual', 'success')`, runID, agentID, env.Workspace.ID, env.User.ID); err != nil {
		t.Fatalf("run: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into agent_actions (id, run_id, object_type, object_id, operation, risk, status, tool_name, undo_payload, undo_expires_at, executed_at)
		values ($1, $2, 'task', $3, 'update', 'low', 'done', 'tasks.update', $4, now() + interval '24 hours', now())`,
		actionID, runID, taskID, raw); err != nil {
		t.Fatalf("action: %v", err)
	}
	return actionID
}

func TestExecuteUndoRestoresTheSnapshotAndRefusesLaterChanges(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "builtin", Name: "Undo agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}

	taskID := uuid.New()
	if _, err := env.Pool.Exec(ctx, `insert into tasks (id, workspace_id, title, description, status, created_by_id)
		values ($1, $2, 'before', 'original', 'todo', $3)`, taskID, env.Workspace.ID, env.User.ID); err != nil {
		t.Fatalf("task: %v", err)
	}
	before, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: taskID, WorkspaceID: env.Workspace.ID})
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	snapshot, _ := json.Marshal(before)

	// the agent updates the task: the post-execution version is stamped
	if _, err := env.Pool.Exec(ctx, `update tasks set title = 'after', description = 'agent', updated_at = now() where id = $1`, taskID); err != nil {
		t.Fatalf("update task: %v", err)
	}
	executed, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: taskID, WorkspaceID: env.Workspace.ID})
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	version := executed.UpdatedAt.Time
	payload := undoPayload{Op: "restore", ObjectType: "task", ObjectID: taskID, Version: &version, Snapshot: snapshot, Assignees: []uuid.UUID{env.User.ID}}
	actionID := doneAction(t, env, agentRow.ID, uuid.New(), taskID, payload)

	if _, err := ExecuteUndo(ctx, env.Queries, env.Workspace.ID, actionID); err != nil {
		t.Fatalf("undo: %v", err)
	}
	restored, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: taskID, WorkspaceID: env.Workspace.ID})
	if err != nil {
		t.Fatalf("reload restored task: %v", err)
	}
	if restored.Title != "before" || restored.Description != "original" {
		t.Fatalf("task not restored: %+v", restored)
	}
	assignees, err := env.Queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: taskID, WorkspaceID: env.Workspace.ID})
	if err != nil || len(assignees) != 1 || assignees[0].ID != env.User.ID {
		t.Fatalf("assignees = %+v, err = %v", assignees, err)
	}

	// a change after execution makes the same payload stale
	version = restored.UpdatedAt.Time
	payload.Version = &version
	actionID = doneAction(t, env, agentRow.ID, uuid.New(), taskID, payload)
	if _, err := env.Pool.Exec(ctx, `update tasks set title = 'changed again', updated_at = now() where id = $1`, taskID); err != nil {
		t.Fatalf("second update: %v", err)
	}
	if _, err := ExecuteUndo(ctx, env.Queries, env.Workspace.ID, actionID); !errors.Is(err, ErrUndoConflict) {
		t.Fatalf("err = %v, want ErrUndoConflict", err)
	}
}
