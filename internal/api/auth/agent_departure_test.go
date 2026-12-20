package auth

import (
	"context"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/services/workspaces"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// TestDepartingMemberAgentsAreStopped: removing a member pauses agents/connections and revokes tokens (FR-10, AC-5).
func TestDepartingMemberAgentsAreStopped(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	workspace := newWorkspace(t, env)
	member := env.AddMemberTo(t, workspace.ID, "Departing Member")

	agent, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.Must(uuid.NewV7()), WorkspaceID: workspace.ID, OwnerID: member.User.ID,
		Kind: "builtin", Name: "Member agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}

	client, err := env.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID: uuid.Must(uuid.NewV7()), Name: "Test client", RedirectUris: []byte("[]"), Status: "approved",
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	connection, err := env.Queries.CreateAgentConnection(ctx, repository.CreateAgentConnectionParams{
		ID: uuid.Must(uuid.NewV7()), AgentID: agent.ID, ClientID: client.ID,
		UserID: member.User.ID, WorkspaceID: workspace.ID, Scopes: []byte(`["mcp:read"]`),
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	const tokenHash = "departure-test-token"
	if _, err := env.Queries.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
		ID: uuid.Must(uuid.NewV7()), ClientID: client.ID, ConnectionID: connection.ID,
		UserID: member.User.ID, WorkspaceID: workspace.ID, Kind: "access",
		TokenHash: tokenHash, FamilyID: uuid.Must(uuid.NewV7()), Scopes: []byte(`["mcp:read"]`),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}

	if err := workspaces.RemoveMember(ctx, env.Queries, workspace.ID, member.User.ID); err != nil {
		t.Fatalf("remove member: %v", err)
	}

	if paused, err := env.Queries.GetAgentById(ctx, agent.ID); err != nil || paused.Status != "paused" {
		t.Fatalf("agent status = %v (%v), want paused", paused.Status, err)
	}
	if suspended, err := env.Queries.GetAgentConnection(ctx, connection.ID); err != nil || suspended.Status != "suspended" {
		t.Fatalf("connection status = %v (%v), want suspended", suspended.Status, err)
	}
	if token, err := env.Queries.GetOAuthTokenByHash(ctx, tokenHash); err != nil || !token.RevokedAt.Valid {
		t.Fatalf("token revoked_at = %v (%v), want a revocation", token.RevokedAt, err)
	}
}
