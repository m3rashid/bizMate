package mcp

import (
	"context"
	"errors"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/agents"
	envpkg "bizMate/internal/platform/env"
	"bizMate/internal/services/oauth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// TestMCPReadToolEndToEnd: full external path, bearer -> connection -> agent -> CanActor -> registry -> tool -> read.
func TestMCPReadToolEndToEnd(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	envpkg.Env.McpBaseUrl = "https://mcp.example.test/mcp"

	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID: env.Workspace.ID, Enabled: true, ExternalPolicy: "allowlist",
		ForbiddenObjectTypes: []byte("[]"), ApprovalFloor: []byte("[]"), PoolLimit: 1000,
		PeriodStart:     pgtype.Date{Time: time.Now(), Valid: true},
		BackgroundLimit: 0,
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
		Resource: envpkg.Env.McpBaseUrl,
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}

	// a token minted for another resource (or with no audience) is rejected
	for name, resource := range map[string]string{"wrong audience": "https://other.example/mcp", "no audience": ""} {
		otherSecret := "mcp-e2e-" + name
		if _, err := env.Queries.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
			ID: uuid.Must(uuid.NewV7()), ClientID: client.ID, ConnectionID: connection.ID,
			UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Kind: "access",
			TokenHash: oauth.HashSecret(otherSecret), FamilyID: uuid.Must(uuid.NewV7()),
			Scopes: []byte(`["mcp:read"]`), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
			Resource: resource,
		}); err != nil {
			t.Fatalf("create %s token: %v", name, err)
		}
		if _, err := ResolveBearer(ctx, env.Queries, "Bearer "+otherSecret); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("%s: err = %v, want ErrUnauthorized", name, err)
		}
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

	// a write through MCP is proposed for approval, never executed directly
	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: uuid.Must(uuid.NewV7()), UserID: env.User.ID, WorkspaceID: env.Workspace.ID,
		ObjectType: repository.TaskObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelCreate,
	}); err != nil {
		t.Fatalf("owner create: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agent.ID, ObjectType: string(repository.TaskObjectType), Level: int32(repository.PermissionLevelCreate),
	}); err != nil {
		t.Fatalf("agent create scope: %v", err)
	}
	if _, err := env.Queries.UpdateConnectionScopes(ctx, repository.UpdateConnectionScopesParams{
		ID: connection.ID, Scopes: []byte(`["mcp:read","mcp:act"]`),
	}); err != nil {
		t.Fatalf("grant act scope: %v", err)
	}
	session.Tier = agents.MCPTierAct

	response = decodeResponse(t, server.Handle(ctx, session, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tasks.create","arguments":{"title":"Follow up"}}}`)))
	if response.Error != nil {
		t.Fatalf("write call error: %+v", response.Error)
	}
	result, _ = response.Result.(map[string]interface{})
	proposal, _ := result["structuredContent"].(map[string]interface{})
	if proposal["status"] != "approval_required" {
		t.Fatalf("write was not parked for approval: %+v", result)
	}
	approvalID, err := uuid.Parse(proposal["approvalId"].(string))
	if err != nil {
		t.Fatalf("approval id: %v", err)
	}
	approval, err := env.Queries.GetApprovalRequest(ctx, approvalID)
	if err != nil || approval.Status != "pending" {
		t.Fatalf("approval = %+v, err = %v", approval, err)
	}

	// act-within-scope executes a low-risk in-scope write directly
	if _, err := env.Pool.Exec(ctx, `update agents set approval_policy = 'act_within_scope' where id = $1`, agent.ID); err != nil {
		t.Fatalf("policy: %v", err)
	}
	session.Tier = agents.MCPTierAct
	response = decodeResponse(t, server.Handle(ctx, session, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"tasks.create","arguments":{"title":"Direct write"}}}`)))
	if response.Error != nil {
		t.Fatalf("direct write error: %+v", response.Error)
	}
	result, _ = response.Result.(map[string]interface{})
	if proposal, _ := result["structuredContent"].(map[string]interface{}); proposal["status"] == "approval_required" {
		t.Fatalf("act-within-scope still parked the write: %+v", result)
	}

	// events.create also needs the object id outside the approval path
	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: uuid.Must(uuid.NewV7()), UserID: env.User.ID, WorkspaceID: env.Workspace.ID,
		ObjectType: repository.CalendarEventObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelCreate,
	}); err != nil {
		t.Fatalf("owner calendar create: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agent.ID, ObjectType: string(repository.CalendarEventObjectType), Level: int32(repository.PermissionLevelCreate),
	}); err != nil {
		t.Fatalf("agent calendar scope: %v", err)
	}
	response = decodeResponse(t, server.Handle(ctx, session, []byte(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"events.create","arguments":{"name":"Direct event","start_time":"2026-12-16T09:00:00Z","end_time":"2026-12-16T10:00:00Z"}}}`)))
	if response.Error != nil {
		t.Fatalf("direct event create error: %+v", response.Error)
	}

	// a draft scope never executes: the same tool is proposed instead
	session.Tier = agents.MCPTierDraft
	response = decodeResponse(t, server.Handle(ctx, session, []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"tasks.create","arguments":{"title":"Draft write"}}}`)))
	if response.Error != nil {
		t.Fatalf("draft write error: %+v", response.Error)
	}
	result, _ = response.Result.(map[string]interface{})
	if proposal, _ := result["structuredContent"].(map[string]interface{}); proposal["status"] != "approval_required" {
		t.Fatalf("draft scope executed the write: %+v", result)
	}
}
