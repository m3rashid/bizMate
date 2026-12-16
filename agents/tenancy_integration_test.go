package agents

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/repository"
	"bizMate/services/credits"
	permissionservice "bizMate/services/permissions"
	"bizMate/services/tasks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// enableAgentsFor turns the workspace policy on; the pool limit makes the
// budget check pass without creating accounts.
func enableAgentsFor(t *testing.T, env *harness.Env, workspaceID uuid.UUID) {
	t.Helper()
	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(context.Background(), repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID: workspaceID, Enabled: true, ExternalPolicy: "allowlist",
		ForbiddenObjectTypes: []byte("[]"), ApprovalFloor: []byte("[]"), PoolLimit: 1000,
		PeriodStart:     pgtype.Date{Time: time.Now(), Valid: true},
		BackgroundLimit: 0,
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}
}

// newScopedAgent creates an agent owned by ownerID with one task scope.
func newScopedAgent(t *testing.T, env *harness.Env, ownerID uuid.UUID, level repository.PermissionLevel) repository.Agent {
	t.Helper()
	ctx := context.Background()
	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: ownerID,
		Kind: "builtin", Name: "Tenancy agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agentRow.ID, ObjectType: string(repository.TaskObjectType), Level: int32(level),
	}); err != nil {
		t.Fatalf("scope: %v", err)
	}
	return agentRow
}

// approvedCreate parks a tasks.create proposal, stamps the decision a human
// would give (ApproveAndResume without its async resume), and returns the
// action so the caller controls when execution happens.
func approvedCreate(t *testing.T, env *harness.Env, agentRow repository.Agent, ownerID uuid.UUID) repository.AgentAction {
	t.Helper()
	ctx := context.Background()

	runID := uuid.New()
	if _, err := env.Queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
		ID: runID, AgentID: agentRow.ID, WorkspaceID: env.Workspace.ID, OwnerID: ownerID,
		Trigger: "manual", Prompt: "create a task",
	}); err != nil {
		t.Fatalf("run: %v", err)
	}
	run, err := env.Queries.ClaimAgentRun(ctx, runID)
	if err != nil {
		t.Fatalf("claim run: %v", err)
	}

	tool, ok := DefaultRegistry().Get("tasks.create")
	if !ok {
		t.Fatal("tasks.create not registered")
	}
	approvalID, err := ProposeAction(ctx, env.Queries, run, agentRow, tool, json.RawMessage(`{"title":"tenancy probe"}`))
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	approval, err := env.Queries.GetApprovalRequest(ctx, approvalID)
	if err != nil {
		t.Fatalf("approval: %v", err)
	}

	note := "approved in test"
	if _, err := env.Queries.DecideApprovalRequest(ctx, repository.DecideApprovalRequestParams{
		ID: approvalID, Status: "approved", ApproverID: pgtype.UUID{Bytes: ownerID, Valid: true}, DecisionNote: &note,
	}); err != nil {
		t.Fatalf("decide: %v", err)
	}
	if _, err := env.Queries.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID: approval.ActionID, Status: "approved", Status_2: "pending_approval",
	}); err != nil {
		t.Fatalf("approve action: %v", err)
	}
	if _, err := env.Queries.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID: runID, Status: "queued", Status_2: "waiting_approval",
	}); err != nil {
		t.Fatalf("queue run: %v", err)
	}

	action, err := env.Queries.GetAgentAction(ctx, approval.ActionID)
	if err != nil {
		t.Fatalf("action: %v", err)
	}
	return action
}

func secondWorkspace(t *testing.T, env *harness.Env) repository.Workspace {
	t.Helper()
	description := "second tenant"
	workspace, err := env.Queries.CreateWorkspace(context.Background(), repository.CreateWorkspaceParams{
		ID: uuid.New(), Name: "Other tenant", Color: "#111111", Description: &description, CreatedByID: env.User.ID,
	})
	if err != nil {
		t.Fatalf("second workspace: %v", err)
	}
	return workspace
}

// TestWorkspaceQueriesStayInsideTheTenant checks the query layer, not just the
// permission layer: an actor who is legitimately an admin of workspace A must
// still never reach B's rows, because every query is filtered by workspace.
func TestWorkspaceQueriesStayInsideTheTenant(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	other := secondWorkspace(t, env)
	taskID := uuid.New()
	if _, err := env.Pool.Exec(ctx, `insert into tasks (id, workspace_id, title, description, status, created_by_id)
		values ($1, $2, 'tenant-b-secret', 'belongs to B', 'todo', $3)`, taskID, other.ID, env.User.ID); err != nil {
		t.Fatalf("task in B: %v", err)
	}

	// the fixture user is a workspace admin, so the permission check passes;
	// only the tenant filter stands between them and B's data
	actor := permissionservice.Actor{UserID: env.User.ID, WorkspaceID: env.Workspace.ID}
	toolEnv := ToolEnv{Actor: actor, Queries: env.Queries}
	registry := DefaultRegistry()

	if _, err := registry.Invoke(ctx, toolEnv, "tasks.get", json.RawMessage(`{"id":"`+taskID.String()+`"}`)); !errors.Is(err, tasks.ErrTaskNotFound) {
		t.Fatalf("cross-tenant get err = %v, want ErrTaskNotFound", err)
	}

	if _, err := registry.Invoke(ctx, toolEnv, "tasks.update", json.RawMessage(`{"id":"`+taskID.String()+`","title":"hijacked"}`)); !errors.Is(err, tasks.ErrTaskNotFound) {
		t.Fatalf("cross-tenant update err = %v, want ErrTaskNotFound", err)
	}
	untouched, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: taskID, WorkspaceID: other.ID})
	if err != nil || untouched.Title != "tenant-b-secret" {
		t.Fatalf("task = %+v, err = %v; cross-tenant update must not mutate it", untouched, err)
	}

	result, err := registry.Invoke(ctx, toolEnv, "tasks.list", json.RawMessage(`{"search":"tenant-b-secret"}`))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, task := range result.Data.([]repository.Task) {
		if task.WorkspaceID != env.Workspace.ID {
			t.Fatalf("list leaked task %s from workspace %s", task.ID, task.WorkspaceID)
		}
	}

	// and the permission layer itself refuses a workspace the user is not in
	reason, err := permissionservice.CanActor(ctx, permissionservice.Actor{UserID: env.User.ID, WorkspaceID: other.ID},
		repository.TaskObjectType, uuid.Nil, repository.PermissionLevelRead)
	if err != nil || reason != permissionservice.ReasonNotMember {
		t.Fatalf("reason = %q, err = %v, want not_member", reason, err)
	}
}

// TestExecutionRechecksPermissionAfterApproval covers the window between a
// human approving and the worker executing: the owner's permission is
// re-evaluated at execution, not trusted from the proposal. The kept-permission
// case is the control: if the re-check were removed, the denied cases would
// execute and fail here.
func TestExecutionRechecksPermissionAfterApproval(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	enableAgentsFor(t, env, env.Workspace.ID)

	owner := env.AddMember(t, "Approved owner")
	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: uuid.New(), UserID: owner.User.ID, WorkspaceID: env.Workspace.ID,
		ObjectType: repository.TaskObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelCreate,
	}); err != nil {
		t.Fatalf("permission: %v", err)
	}
	agentRow := newScopedAgent(t, env, owner.User.ID, repository.PermissionLevelCreate)

	// control: permission intact, execution succeeds and creates the proposed object
	action := approvedCreate(t, env, agentRow, owner.User.ID)
	ExecuteApprovedAction(ctx, env.Queries, action.ID)
	if got := actionStatus(t, env, action.ID); got != "done" {
		t.Fatalf("control action = %q, want done", got)
	}
	if _, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: action.ObjectID, WorkspaceID: env.Workspace.ID}); err != nil {
		t.Fatalf("control task: %v", err)
	}

	// owner demoted after the approval: nothing executes
	action = approvedCreate(t, env, agentRow, owner.User.ID)
	if _, err := env.Pool.Exec(ctx, `delete from bare_permissions where user_id = $1 and workspace_id = $2`, owner.User.ID, env.Workspace.ID); err != nil {
		t.Fatalf("demote: %v", err)
	}
	ExecuteApprovedAction(ctx, env.Queries, action.ID)
	if got := actionStatus(t, env, action.ID); got != "failed" {
		t.Fatalf("demoted action = %q, want failed", got)
	}
	if _, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: action.ObjectID, WorkspaceID: env.Workspace.ID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("task created without permission: err = %v", err)
	}

	// owner removed from the workspace entirely: nothing executes either
	action = approvedCreate(t, env, agentRow, owner.User.ID)
	if err := env.Queries.RemoveUserFromWorkspace(ctx, repository.RemoveUserFromWorkspaceParams{UserID: owner.User.ID, WorkspaceID: env.Workspace.ID}); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	ExecuteApprovedAction(ctx, env.Queries, action.ID)
	if got := actionStatus(t, env, action.ID); got != "failed" {
		t.Fatalf("removed-owner action = %q, want failed", got)
	}
}

// TestCreditsStayInTheirWorkspace: a reservation for workspace A must never
// create or touch accounts of workspace B.
func TestCreditsStayInTheirWorkspace(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	enableAgentsFor(t, env, env.Workspace.ID)
	other := secondWorkspace(t, env)
	enableAgentsFor(t, env, other.ID)

	if _, err := credits.ReserveFor(ctx, env.Workspace.ID, env.User.ID, uuid.Nil, uuid.Nil, 10, credits.TargetUser); err != nil {
		t.Fatalf("reserve: %v", err)
	}

	var leaked int
	if err := env.Pool.QueryRow(ctx, `select count(*) from credit_accounts where workspace_id = $1`, other.ID).Scan(&leaked); err != nil {
		t.Fatalf("count: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("workspace B has %d credit accounts after a reservation in A", leaked)
	}
	pool, err := env.Queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{
		WorkspaceID: env.Workspace.ID, PeriodStart: pgtype.Date{Time: credits.CurrentPeriod(), Valid: true},
	})
	if err != nil || pool.Reserved != 10 {
		t.Fatalf("pool reserved = %d, err = %v, want 10", pool.Reserved, err)
	}
}
