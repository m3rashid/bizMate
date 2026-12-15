package mcp

import (
	"context"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	agentmcp "bizMate/mcp"
	"bizMate/repository"
	"bizMate/services/oauth"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func postMCP(server *httptest.Server, token, sessionID, body string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	return req, nil
}

// TestStreamToolCallElicitsAndDeclines drives the real SSE path: a tools/call
// that proposes a write keeps the response open, sends elicitation/create, and
// a mock client's answer declines it and cancels the run.
func TestStreamToolCallElicitsAndDeclines(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	utils.Env.McpBaseUrl = "https://mcp.example.test/mcp"
	utils.Env.McpSessionSecret = "sse-test-secret"
	newElicitationID = func() string { return "sse-test-elicitation" }
	t.Cleanup(func() { newElicitationID = uuid.NewString })

	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID: env.Workspace.ID, Enabled: true, ExternalPolicy: "allowlist",
		ForbiddenObjectTypes: []byte("[]"), ApprovalFloor: []byte("[]"), PoolLimit: 1000,
		PeriodStart:     pgtype.Date{Time: time.Now(), Valid: true},
		BackgroundLimit: pgtype.Numeric{Int: big.NewInt(0), Valid: true},
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}
	for _, level := range []repository.PermissionLevel{repository.PermissionLevelRead, repository.PermissionLevelCreate} {
		if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
			ID: uuid.New(), UserID: env.User.ID, WorkspaceID: env.Workspace.ID,
			ObjectType: repository.TaskObjectType, ObjectID: uuid.Nil, Level: level,
		}); err != nil {
			t.Fatalf("owner permission: %v", err)
		}
	}
	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "external", Name: "SSE agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agentRow.ID, ObjectType: string(repository.TaskObjectType),
		Level: int32(repository.PermissionLevelRead | repository.PermissionLevelCreate),
	}); err != nil {
		t.Fatalf("scope: %v", err)
	}
	client, err := env.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID: uuid.New(), Name: "SSE client", RedirectUris: []byte("[]"), Status: "approved",
	})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	if _, err := env.Queries.UpsertAllowedClient(ctx, repository.UpsertAllowedClientParams{
		WorkspaceID: env.Workspace.ID, ClientID: client.ID, MaxScopes: []byte(`["mcp:read","mcp:act"]`), RequireApproval: false,
	}); err != nil {
		t.Fatalf("allow client: %v", err)
	}
	connection, err := env.Queries.CreateAgentConnection(ctx, repository.CreateAgentConnectionParams{
		ID: uuid.New(), AgentID: agentRow.ID, ClientID: client.ID,
		UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Scopes: []byte(`["mcp:read","mcp:act"]`),
	})
	if err != nil {
		t.Fatalf("connection: %v", err)
	}
	const secret = "sse-e2e-token"
	if _, err := env.Queries.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
		ID: uuid.New(), ClientID: client.ID, ConnectionID: connection.ID,
		UserID: env.User.ID, WorkspaceID: env.Workspace.ID, Kind: "access",
		TokenHash: oauth.HashSecret(secret), FamilyID: uuid.New(),
		Scopes: []byte(`["mcp:read","mcp:act"]`), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
		Resource: utils.Env.McpBaseUrl,
	}); err != nil {
		t.Fatalf("token: %v", err)
	}

	mux := http.NewServeMux()
	SetupHTTP(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	// initialize first: the signed session carries the elicitation capability
	initReq, err := postMCP(server, secret, "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{"elicitation":{}},"clientInfo":{"name":"mock","version":"1"}}}`)
	if err != nil {
		t.Fatalf("initialize request: %v", err)
	}
	initResp, err := server.Client().Do(initReq)
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	sessionID := initResp.Header.Get("Mcp-Session-Id")
	initResp.Body.Close()
	if sessionID == "" {
		t.Fatal("initialize issued no session id")
	}

	type outcome struct {
		body string
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		req, err := postMCP(server, secret, sessionID, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tasks.create","arguments":{"title":"SSE write"}}}`)
		if err != nil {
			done <- outcome{err: err}
			return
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			done <- outcome{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		done <- outcome{body: string(body), err: err}
	}()

	// a mock client answers the elicitation; resolving before the handler
	// registers is safe because the answer is persisted and polled
	time.Sleep(100 * time.Millisecond)
	if !elicitations.Resolve(ctx, env.Queries, "sse-test-elicitation", agentmcp.ElicitationResponse{Action: "decline"}) {
		t.Fatal("the elicitation answer was not accepted")
	}

	var got outcome
	select {
	case got = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the SSE stream did not finish")
	}
	if got.err != nil {
		t.Fatalf("stream: %v", got.err)
	}
	for _, want := range []string{"elicitation/create", "sse-test-elicitation", "Declined."} {
		if !strings.Contains(got.body, want) {
			t.Fatalf("stream missing %q: %s", want, got.body)
		}
	}

	// declining rejects the proposal and cancels its run
	var canceled int
	if err := env.Pool.QueryRow(ctx, `select count(*) from agent_runs where agent_id = $1 and status = 'canceled'`, agentRow.ID).Scan(&canceled); err != nil {
		t.Fatalf("count runs: %v", err)
	}
	if canceled != 1 {
		t.Fatalf("canceled runs = %d, want 1", canceled)
	}
}
