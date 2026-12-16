package agents

import (
	"context"
	"encoding/json"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"
	"bizMate/services/credits"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func testAgent(t *testing.T, env *harness.Env, name string) repository.Agent {
	t.Helper()
	// a fresh owner: only one builtin agent per owner and workspace may exist
	owner := env.AddMember(t, name+" owner")
	agentRow, err := env.Queries.CreateAgent(context.Background(), repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: owner.User.ID,
		Kind: "builtin", Name: name, ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}
	return agentRow
}

// A stale run message must never re-execute a run whose approved action is
// waiting to be resumed: only the approval path may claim it.
func TestStaleRunMessageCannotClaimARunWithAnApprovedAction(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	agentRow := testAgent(t, env, "Fenced agent")

	runID, actionID, _ := parkAction(t, env, agentRow.ID, agentRow.OwnerID)
	if _, err := env.Pool.Exec(ctx, `update agent_actions set status = 'approved' where id = $1`, actionID); err != nil {
		t.Fatalf("approve action: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `update agent_runs set status = 'queued' where id = $1`, runID); err != nil {
		t.Fatalf("requeue run: %v", err)
	}

	ExecuteRun(ctx, env.Queries, runID)
	if run, err := env.Queries.GetAgentRun(ctx, runID); err != nil || run.Status != "queued" {
		t.Fatalf("run = %+v, err = %v: a stale message must not claim it", run, err)
	}
	// the resume claim is not fenced
	if _, err := env.Queries.ClaimAgentRunForResume(ctx, runID); err != nil {
		t.Fatalf("resume claim refused: %v", err)
	}
}

// A scheduled run is metered against the background bucket, so the pre-run
// budget gate must check that bucket, not the interactive pool.
func TestBudgetGateChecksTheRunsOwnBucket(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	// its own workspace: the drained pool must not disturb the other tests
	description := "budget gate probe"
	workspace, err := env.Queries.CreateWorkspace(ctx, repository.CreateWorkspaceParams{
		ID: uuid.Must(uuid.NewV7()), Name: "Budget gate", Color: "#000000", Description: &description, CreatedByID: env.User.ID,
	})
	if err != nil {
		t.Fatalf("workspace: %v", err)
	}
	if err := env.Queries.AddUserToWorkspace(ctx, repository.AddUserToWorkspaceParams{UserID: env.User.ID, WorkspaceID: workspace.ID}); err != nil {
		t.Fatalf("membership: %v", err)
	}

	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}
	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID: workspace.ID, Enabled: true, ExternalPolicy: "allowlist",
		ForbiddenObjectTypes: []byte("[]"), ApprovalFloor: []byte("[]"),
		PoolLimit: 100, PeriodStart: period, BackgroundEnabled: true, BackgroundLimit: 1000,
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}
	poolID := uuid.Must(uuid.NewV7())
	if err := env.Queries.InsertPoolAccount(ctx, repository.InsertPoolAccountParams{
		ID: poolID, WorkspaceID: workspace.ID, PeriodStart: period, Limit: 100,
	}); err != nil {
		t.Fatalf("pool: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `update credit_accounts set used = "limit" where id = $1`, poolID); err != nil {
		t.Fatalf("drain pool: %v", err)
	}

	run := repository.AgentRun{WorkspaceID: workspace.ID, OwnerID: env.User.ID, Trigger: "manual"}
	if exhausted, err := BudgetExhausted(ctx, env.Queries, run); err != nil || !exhausted {
		t.Fatalf("manual run with an exhausted pool = %v, %v", exhausted, err)
	}
	run.Trigger = "schedule"
	if exhausted, err := BudgetExhausted(ctx, env.Queries, run); err != nil || exhausted {
		t.Fatalf("scheduled run must be charged to the background bucket = %v, %v", exhausted, err)
	}
}

// Lost queue messages are re-sent and work that died mid-flight is failed.
func TestReconcileRequeuesLostWorkAndReapsDeadRuns(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	agentRow := testAgent(t, env, "Reconciled agent")

	// a queued run whose message never made it
	lostRunID, _, _ := parkAction(t, env, agentRow.ID, agentRow.OwnerID)
	// an approved action whose resume message never made it
	approvedRunID, approvedActionID, _ := parkAction(t, env, agentRow.ID, agentRow.OwnerID)
	if _, err := env.Pool.Exec(ctx, `update agent_actions set status = 'approved' where id = $1`, approvedActionID); err != nil {
		t.Fatalf("approve action: %v", err)
	}
	// a run whose worker died while a tool was executing
	deadRunID, deadActionID, _ := parkAction(t, env, agentRow.ID, agentRow.OwnerID)
	if _, err := env.Pool.Exec(ctx, `update agent_actions set status = 'executing' where id = $1`, deadActionID); err != nil {
		t.Fatalf("execute action: %v", err)
	}

	if _, err := env.Pool.Exec(ctx, `update agent_runs set status = 'queued', updated_at = now() - interval '10 minutes' where id in ($1, $2)`, lostRunID, approvedRunID); err != nil {
		t.Fatalf("age queued runs: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `update agent_runs set status = 'running', updated_at = now() - interval '1 hour' where id = $1`, deadRunID); err != nil {
		t.Fatalf("age running run: %v", err)
	}

	queue := utils.NewMemoryQueue()
	SetQueue(queue)
	defer SetQueue(nil)

	ReconcileOnce(ctx)

	messages, err := queue.Receive(ctx, 10)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	got := map[string]uuid.UUID{}
	for _, message := range messages {
		var job Job
		if err := json.Unmarshal(message.Body, &job); err != nil {
			t.Fatalf("job: %v", err)
		}
		if job.Kind == JobKindRun {
			got["run:"+job.RunID.String()] = job.RunID
		}
		if job.Kind == JobKindApprovalResume {
			got["resume:"+job.ActionID.String()] = job.ActionID
		}
	}
	if _, ok := got["run:"+lostRunID.String()]; !ok {
		t.Fatal("lost queued run was not re-enqueued")
	}
	if _, ok := got["resume:"+approvedActionID.String()]; !ok {
		t.Fatal("approved action was not re-enqueued")
	}

	deadRun, err := env.Queries.GetAgentRun(ctx, deadRunID)
	if err != nil || deadRun.Status != "failed" || deadRun.ErrorCode == nil || *deadRun.ErrorCode != "run_timeout" {
		t.Fatalf("dead run = %+v, err = %v", deadRun, err)
	}
	deadAction, err := env.Queries.GetAgentAction(ctx, deadActionID)
	if err != nil || deadAction.Status != "failed" {
		t.Fatalf("dead action = %+v, err = %v", deadAction, err)
	}
}
