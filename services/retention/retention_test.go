package retention

import (
	"context"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func TestRunClearsOldPromptsAndEvents(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID:             uuid.New(),
		WorkspaceID:    env.Workspace.ID,
		OwnerID:        env.User.ID,
		Kind:           "builtin",
		Name:           "Retention",
		ApprovalPolicy: "read_only",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}

	makeRun := func(prompt string) repository.AgentRun {
		run, err := env.Queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
			ID:          uuid.New(),
			AgentID:     agentRow.ID,
			WorkspaceID: env.Workspace.ID,
			OwnerID:     env.User.ID,
			Trigger:     "manual",
			Prompt:      prompt,
		})
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		return run
	}

	oldRun := makeRun("old secret")
	freshRun := makeRun("fresh prompt")

	oldEvent, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: oldRun.ID, Type: "text.delta", Payload: []byte(`{"text":"old"}`)})
	if err != nil {
		t.Fatalf("event: %v", err)
	}
	freshEvent, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: freshRun.ID, Type: "text.delta", Payload: []byte(`{"text":"fresh"}`)})
	if err != nil {
		t.Fatalf("event: %v", err)
	}

	if _, err := env.Pool.Exec(ctx, "update agent_runs set status = 'success', updated_at = now() - interval '100 days' where id = $1", oldRun.ID); err != nil {
		t.Fatalf("age run: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, "update agent_run_events set created_at = now() - interval '40 days' where id = $1", oldEvent.ID); err != nil {
		t.Fatalf("age event: %v", err)
	}

	stats, err := Run(ctx, env.Queries, DefaultConfig())
	if err != nil {
		t.Fatalf("retention: %v", err)
	}
	if stats.PromptsCleared < 1 || stats.EventsDeleted < 1 {
		t.Fatalf("stats = %+v", stats)
	}

	agedRun, err := env.Queries.GetAgentRun(ctx, oldRun.ID)
	if err != nil {
		t.Fatalf("reload run: %v", err)
	}
	if agedRun.Prompt != "" {
		t.Fatalf("old prompt kept: %q", agedRun.Prompt)
	}

	keptRun, err := env.Queries.GetAgentRun(ctx, freshRun.ID)
	if err != nil {
		t.Fatalf("reload fresh run: %v", err)
	}
	if keptRun.Prompt != "fresh prompt" {
		t.Fatalf("fresh prompt lost: %q", keptRun.Prompt)
	}

	oldEvents, err := env.Queries.ListAgentRunEventsAfter(ctx, repository.ListAgentRunEventsAfterParams{RunID: oldRun.ID, Seq: 0})
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(oldEvents) != 0 {
		t.Fatalf("old events kept: %d", len(oldEvents))
	}

	freshEvents, err := env.Queries.ListAgentRunEventsAfter(ctx, repository.ListAgentRunEventsAfterParams{RunID: freshRun.ID, Seq: 0})
	if err != nil {
		t.Fatalf("list fresh events: %v", err)
	}
	if len(freshEvents) != 1 || freshEvents[0].ID != freshEvent.ID {
		t.Fatalf("fresh event lost: %+v", freshEvents)
	}
}

func TestRunPrunesEveryRuleAndDryRunChangesNothing(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "external", Name: "Retention external", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}
	clientID := uuid.New()
	if _, err := env.Pool.Exec(ctx, `insert into oauth_clients (id, name, status) values ($1, 'Retention client', 'approved')`, clientID); err != nil {
		t.Fatalf("client: %v", err)
	}
	connectionID := uuid.New()
	if _, err := env.Pool.Exec(ctx, `insert into agent_connections (id, agent_id, client_id, user_id, workspace_id, status, revoked_at)
		values ($1, $2, $3, $4, $5, 'revoked', now() - interval '400 days')`,
		connectionID, agentRow.ID, clientID, env.User.ID, env.Workspace.ID); err != nil {
		t.Fatalf("connection: %v", err)
	}

	// authorization codes: kept for a day after expiry
	if _, err := env.Pool.Exec(ctx, `insert into oauth_authorization_codes
		(code_hash, client_id, user_id, workspace_id, scopes, redirect_uri, code_challenge, resource, expires_at)
		values ('retention-old-code', $1, $2, $3, '[]', 'https://x/cb', 'challenge', 'https://x/mcp', now() - interval '2 days'),
		       ('retention-fresh-code', $1, $2, $3, '[]', 'https://x/cb', 'challenge', 'https://x/mcp', now() - interval '1 hour')`,
		clientID, env.User.ID, env.Workspace.ID); err != nil {
		t.Fatalf("codes: %v", err)
	}

	// an expired token on the revoked connection
	if _, err := env.Pool.Exec(ctx, `insert into oauth_tokens
		(id, client_id, connection_id, user_id, workspace_id, kind, token_hash, family_id, scopes, expires_at)
		values ($1, $2, $3, $4, $5, 'access', 'retention-token', $6, '[]', now() - interval '40 days')`,
		uuid.New(), clientID, connectionID, env.User.ID, env.Workspace.ID, uuid.New()); err != nil {
		t.Fatalf("token: %v", err)
	}

	// one old decided approval and one pending approval of the same age
	runID, actionID, oldApprovalID, pendingApprovalID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := env.Pool.Exec(ctx, `insert into agent_runs (id, agent_id, workspace_id, owner_id, trigger) values ($1, $2, $3, $4, 'manual')`,
		runID, agentRow.ID, env.Workspace.ID, env.User.ID); err != nil {
		t.Fatalf("run: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into agent_actions (id, run_id, object_type, object_id, operation, risk, status, tool_name)
		values ($1, $2, 'task', $3, 'create', 'low', 'done', 'tasks.create')`, actionID, runID, uuid.New()); err != nil {
		t.Fatalf("action: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into approval_requests (id, action_id, owner_id, status, decided_at, created_at)
		values ($1, $2, $3, 'approved', now() - interval '400 days', now() - interval '400 days')`,
		oldApprovalID, actionID, env.User.ID); err != nil {
		t.Fatalf("approval: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into approval_requests (id, action_id, owner_id, status, created_at)
		values ($1, (select id from agent_actions where id = $2), $3, 'pending', now() - interval '400 days')
		on conflict do nothing`, pendingApprovalID, actionID, env.User.ID); err != nil {
		// action_id is unique, so the pending approval needs its own action
		secondActionID := uuid.New()
		if _, err := env.Pool.Exec(ctx, `insert into agent_actions (id, run_id, object_type, object_id, operation, risk, status, tool_name)
			values ($1, $2, 'task', $3, 'create', 'low', 'pending_approval', 'tasks.create')`, secondActionID, runID, uuid.New()); err != nil {
			t.Fatalf("second action: %v", err)
		}
		if _, err := env.Pool.Exec(ctx, `insert into approval_requests (id, action_id, owner_id, status, created_at)
			values ($1, $2, $3, 'pending', now() - interval '400 days')`, pendingApprovalID, secondActionID, env.User.ID); err != nil {
			t.Fatalf("pending approval: %v", err)
		}
	}

	// one old account with no ledger rows (prunable) and one with a ledger row
	prunableAccountID, ledgerAccountID := uuid.New(), uuid.New()
	if _, err := env.Pool.Exec(ctx, `insert into credit_accounts (id, workspace_id, kind, period_start, "limit")
		values ($1, $2, 'pool', current_date - interval '3 years', 10),
		       ($3, $2, 'background', current_date - interval '3 years', 10)`,
		prunableAccountID, env.Workspace.ID, ledgerAccountID); err != nil {
		t.Fatalf("accounts: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `insert into credit_ledger (id, step_id, account_id, kind, reserved_delta)
		values ($1, $2, $3, 'reserve', 1)`, uuid.New(), uuid.New(), ledgerAccountID); err != nil {
		t.Fatalf("ledger: %v", err)
	}

	stats, err := Run(ctx, env.Queries, DefaultConfig())
	if err != nil {
		t.Fatalf("retention: %v", err)
	}
	if stats.CodesDeleted < 1 || stats.TokensDeleted < 1 || stats.ApprovalsDeleted < 1 || stats.ConnectionsDeleted < 1 || stats.AccountsDeleted < 1 {
		t.Fatalf("stats = %+v", stats)
	}

	exists := func(query string, args ...interface{}) bool {
		t.Helper()
		var count int
		if err := env.Pool.QueryRow(ctx, query, args...).Scan(&count); err != nil {
			t.Fatalf("count: %v", err)
		}
		return count > 0
	}
	if exists(`select count(*) from oauth_authorization_codes where code_hash = 'retention-old-code'`) {
		t.Fatal("expired code was kept past its day")
	}
	if !exists(`select count(*) from oauth_authorization_codes where code_hash = 'retention-fresh-code'`) {
		t.Fatal("recently expired code was deleted too early")
	}
	if exists(`select count(*) from approval_requests where id = $1`, oldApprovalID) {
		t.Fatal("old decided approval was kept")
	}
	if !exists(`select count(*) from approval_requests where id = $1`, pendingApprovalID) {
		t.Fatal("pending approval was deleted")
	}
	if exists(`select count(*) from credit_accounts where id = $1`, prunableAccountID) {
		t.Fatal("old empty account was kept")
	}
	if !exists(`select count(*) from credit_accounts where id = $1`, ledgerAccountID) {
		t.Fatal("account with ledger history was deleted")
	}
	if !exists(`select count(*) from credit_ledger where account_id = $1`, ledgerAccountID) {
		t.Fatal("credit ledger was deleted")
	}

	// dry-run reports the same work but changes nothing
	if _, err := env.Pool.Exec(ctx, `insert into oauth_authorization_codes
		(code_hash, client_id, user_id, workspace_id, scopes, redirect_uri, code_challenge, resource, expires_at)
		values ('retention-dry-code', $1, $2, $3, '[]', 'https://x/cb', 'challenge', 'https://x/mcp', now() - interval '2 days')`,
		clientID, env.User.ID, env.Workspace.ID); err != nil {
		t.Fatalf("dry code: %v", err)
	}
	dry := DefaultConfig()
	dry.DryRun = true
	dryStats, err := Run(ctx, env.Queries, dry)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if dryStats.CodesDeleted < 1 {
		t.Fatalf("dry stats = %+v", dryStats)
	}
	if !exists(`select count(*) from oauth_authorization_codes where code_hash = 'retention-dry-code'`) {
		t.Fatal("dry run deleted the code")
	}
}
