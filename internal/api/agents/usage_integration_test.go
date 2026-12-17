package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/services/credits"

	"github.com/jackc/pgx/v5/pgtype"
)

// A saved policy is the pool budget until the first run materializes the account;
// reporting zero would block that first run from the agent panel.
func TestUsageReportsThePolicyPoolBeforeTheFirstRun(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

	clean := func() {
		_, _ = env.Pool.Exec(context.Background(), `delete from credit_accounts where workspace_id = $1 and period_start = $2`, env.Workspace.ID, period)
		_, _ = env.Pool.Exec(context.Background(), `delete from user_allowances where workspace_id = $1 and period_start = $2`, env.Workspace.ID, period)
		_, _ = env.Pool.Exec(context.Background(), `delete from workspace_agent_policies where workspace_id = $1`, env.Workspace.ID)
	}
	clean()
	t.Cleanup(clean)

	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID:          env.Workspace.ID,
		Enabled:              true,
		ExternalPolicy:       "allowlist",
		ForbiddenObjectTypes: []byte("[]"),
		ApprovalFloor:        []byte("[]"),
		PoolLimit:            1234,
		PeriodStart:          period,
		BackgroundLimit:      567,
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/%s/agents/usage", env.Workspace.ID), nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "Bearer " + env.Token})
	rec := httptest.NewRecorder()
	streamMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data contracts.AgentUsage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Pool.Limit != 1234 {
		t.Fatalf("pool limit = %d, want the policy limit 1234", body.Data.Pool.Limit)
	}
	if body.Data.MyAllowance.Limit != 1234 {
		t.Fatalf("allowance limit = %d, want the pool default 1234", body.Data.MyAllowance.Limit)
	}
	if body.Data.Background.Limit != 567 {
		t.Fatalf("background limit = %d, want the policy limit 567", body.Data.Background.Limit)
	}
}
