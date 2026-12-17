package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"

	"github.com/jackc/pgx/v5/pgtype"
)

func listAgentsForUser(t *testing.T, env *harness.Env) []contracts.Agent {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/%s/agents/all", env.Workspace.ID), nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "Bearer " + env.Token})
	rec := httptest.NewRecorder()
	streamMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data []contracts.Agent `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return body.Data
}

// A member with access gets their builtin agent on first use, and only when the workspace policy allows agents.
func TestListAgentsProvisionsTheDefaultAgent(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	// other tests in this package share the fixture owner and workspace: start from a clean slate and leave one
	if _, err := env.Pool.Exec(ctx, `delete from agents where workspace_id = $1 and owner_id = $2`, env.Workspace.ID, env.User.ID); err != nil {
		t.Fatalf("clean agents: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `delete from workspace_agent_policies where workspace_id = $1`, env.Workspace.ID); err != nil {
		t.Fatalf("clean policy: %v", err)
	}
	defer func() {
		_, _ = env.Pool.Exec(context.Background(), `delete from agents where workspace_id = $1 and owner_id = $2`, env.Workspace.ID, env.User.ID)
	}()

	if agents := listAgentsForUser(t, env); len(agents) != 0 {
		t.Fatalf("provisioned %d agents while the policy was off, want 0", len(agents))
	}

	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID: env.Workspace.ID, Enabled: true, ExternalPolicy: "allowlist",
		ForbiddenObjectTypes: []byte("[]"), ApprovalFloor: []byte("[]"), PoolLimit: 1000,
		PeriodStart: pgtype.Date{Time: time.Now(), Valid: true},
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}

	agents := listAgentsForUser(t, env)
	if len(agents) != 1 || agents[0].Kind != "builtin" || agents[0].OwnerID != env.User.ID || agents[0].ApprovalPolicy != "ask" {
		t.Fatalf("agents = %+v, want one builtin agent owned by the fixture user with approval policy ask", agents)
	}

	scopes, err := env.Queries.ListAgentScopes(ctx, agents[0].ID)
	if err != nil {
		t.Fatalf("scopes: %v", err)
	}
	if len(scopes) != len(defaultAgentObjectTypes) {
		t.Fatalf("got %d scopes, want %d", len(scopes), len(defaultAgentObjectTypes))
	}
	for _, scope := range scopes {
		if repository.PermissionLevel(scope.Level) != repository.PermissionLevelRead {
			t.Fatalf("%s scope = %d, want read", scope.ObjectType, scope.Level)
		}
	}

	// a second call reuses the agent instead of hitting the unique index
	if again := listAgentsForUser(t, env); len(again) != 1 || again[0].ID != agents[0].ID {
		t.Fatalf("agents after second call = %+v, want the same single agent", again)
	}
}
