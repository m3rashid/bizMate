package mcp

import (
	"context"
	"math/big"
	"testing"
	"time"

	"bizMate/agents"
	"bizMate/infra/test/harness"
	"bizMate/repository"
	"bizMate/services/oauth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// TestMCPReadToolEndToEnd walks the whole external path: bearer token ->
// connection -> agent -> CanActor -> registry -> tool -> activity-free read.
func TestMCPReadToolEndToEnd(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID: env.Workspace.ID, Enabled: true, ExternalPolicy: "allowlist",
		ForbiddenObjectTypes: []byte("[]"), ApprovalFloor: []byte("[]"), PoolLimit: 1000,
		PeriodStart:     pgtype.Date{Time: time.Now(), Valid: true},
		BackgroundLimit: pgtype.Numeric{Int: big.NewInt(0), Valid: true},
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}
	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: uuid.Must(uuid.NewV7()), UserID: env.User.ID, WorkspaceID: env.Workspace.ID,
		ObjectType: repository.TaskObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelRead,
	}); err != nil {
		t.Fatalf("owner read: %v", err)
	}

	agent, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.Must(uuid.NewV7()), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "external", Name: "External agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agent.ID, ObjectType: string(repository.TaskObjectType), Level: int32(repository.PermissionLevelRead),
	}); err != nil {
		t.Fatalf("agent scope: %v", err)
	}

	client, err := env.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID: uuid.Must(uuid.NewV7()), Name: "MCP client", RedirectUris: []byte("[]"), Status: "approved",
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	if _, err := env.Queries.UpsertAllowedClient(ctx, repository.UpsertAllowedClientParams{
		WorkspaceID: env.Workspace.ID, ClientID: client.ID, MaxScopes: []byte(`["mcp:read"]`), RequireApproval: false,
	}); err != nil {
		t.Fatalf("allow client: %v", err)
	}
	connection, err := env.Queries.CreateAgentConnection(ctx, repository.CreateAgentConnectionParams{
		ID: uuid.Must(uuid.NewV7()), AgentID: agent.ID, ClientID: client.ID,
		UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Scopes: []byte(`["mcp:read"]`),
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	const secret = "mcp-e2e-token"
	if _, err := env.Queries.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
		ID: uuid.Must(uuid.NewV7()), ClientID: client.ID, ConnectionID: connection.ID,
		UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Kind: "access",
		TokenHash: oauth.HashSecret(secret), FamilyID: uuid.Must(uuid.NewV7()),
		Scopes: []byte(`["mcp:read"]`), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}

	session, err := ResolveBearer(ctx, env.Queries, "Bearer "+secret)
	if err != nil {
		t.Fatalf("resolve bearer: %v", err)
	}

	server := Server{Registry: agents.DefaultRegistry(), Queries: env.Queries}
	response := decodeResponse(t, server.Handle(ctx, session, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
	tools := response.Result.(map[string]interface{})["tools"].([]interface{})
	found := false
	for _, item := range tools {
		if item.(map[string]interface{})["name"] == "tasks.list" {
			found = true
		}
	}
	if !found {
		t.Fatalf("tasks.list missing from %+v", tools)
	}

	response = decodeResponse(t, server.Handle(ctx, session, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tasks.list","arguments":{}}}`)))
	if response.Error != nil {
		t.Fatalf("call error: %+v", response.Error)
	}
	result, _ := response.Result.(map[string]interface{})
	if result["isError"] != false {
		t.Fatalf("call result = %+v", result)
	}
	if _, ok := result["structuredContent"]; !ok {
		t.Fatalf("no structured content in %+v", result)
	}
}
