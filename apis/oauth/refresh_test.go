package oauth

import (
	"context"
	"errors"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// TestRefreshReuseRevokesFamilyAndConnection: replaying a rotated refresh token
// is treated as theft and kills the family and the connection (TRD §10).
func TestRefreshReuseRevokesFamilyAndConnection(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agent, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.Must(uuid.NewV7()), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "external", Name: "External agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}

	client, err := env.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID: uuid.Must(uuid.NewV7()), Name: "Refresh client", RedirectUris: []byte("[]"), Status: "approved",
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	connection, err := env.Queries.CreateAgentConnection(ctx, repository.CreateAgentConnectionParams{
		ID: uuid.Must(uuid.NewV7()), AgentID: agent.ID, ClientID: client.ID,
		UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Scopes: []byte(`["mcp:read"]`),
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	const refreshToken = "old-refresh-token"
	if _, err := env.Queries.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
		ID: uuid.Must(uuid.NewV7()), ClientID: client.ID, ConnectionID: connection.ID,
		UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Kind: "refresh",
		TokenHash: oauthdomain.HashSecret(refreshToken), FamilyID: uuid.Must(uuid.NewV7()),
		Scopes: []byte(`["mcp:read"]`), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}

	service := oauthdomain.Service{Queries: env.Queries}
	if _, err := service.Refresh(ctx, client.ID, refreshToken); err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	if _, err := service.Refresh(ctx, client.ID, refreshToken); !errors.Is(err, oauthdomain.ErrInvalidGrant) {
		t.Fatalf("reuse error = %v, want invalid_grant", err)
	}

	if revoked, err := env.Queries.GetAgentConnection(ctx, connection.ID); err != nil || revoked.Status != "revoked" {
		t.Fatalf("connection status = %v (%v), want revoked", revoked.Status, err)
	}
}
