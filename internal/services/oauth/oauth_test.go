package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func TestPKCE(t *testing.T) {
	verifier := "a-very-long-code-verifier-for-tests-1234567890"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	if !VerifyPKCE(challenge, "S256", verifier) {
		t.Fatal("valid verifier rejected")
	}
	if VerifyPKCE(challenge, "S256", "wrong") {
		t.Fatal("wrong verifier accepted")
	}
	if VerifyPKCE(challenge, "plain", verifier) {
		t.Fatal("plain method must be rejected")
	}
	if VerifyPKCE("", "S256", verifier) {
		t.Fatal("empty challenge accepted")
	}
}

func TestScopes(t *testing.T) {
	if got := ParseScopes("mcp:read  mcp:act mcp:read"); len(got) != 2 || got[0] != "mcp:read" {
		t.Fatalf("ParseScopes() = %v", got)
	}
	if err := ValidateScopes([]string{ScopeRead}, []string{ScopeRead, ScopeAct}); err != nil {
		t.Fatalf("allowed scopes rejected: %v", err)
	}
	if err := ValidateScopes([]string{ScopeAct}, []string{ScopeRead}); err != ErrInvalidScope {
		t.Fatalf("scope outside the allowlist = %v, want ErrInvalidScope", err)
	}
	if err := ValidateScopes([]string{"unknown"}, []string{"unknown"}); err != ErrInvalidScope {
		t.Fatalf("unknown scope = %v, want ErrInvalidScope", err)
	}
}

func TestMCPTierForScopes(t *testing.T) {
	cases := map[string][]string{
		"none":  {},
		"read":  {ScopeRead},
		"draft": {ScopeRead, ScopeDraft},
		"act":   {ScopeRead, ScopeDraft, ScopeAct},
	}
	for want, scopes := range cases {
		if got := MCPTierForScopes(scopes); got != want {
			t.Fatalf("MCPTierForScopes(%v) = %q, want %q", scopes, got, want)
		}
	}
}

func TestAgentScopesForOAuth(t *testing.T) {
	readOnly := AgentScopesForOAuth([]string{ScopeRead})
	if len(readOnly) == 0 {
		t.Fatal("read scope must map to agent scopes")
	}
	for _, scope := range readOnly {
		if scope.Level != repository.PermissionLevelRead {
			t.Fatalf("read scope mapped to level %d", scope.Level)
		}
	}

	acting := AgentScopesForOAuth([]string{ScopeRead, ScopeAct})
	for _, scope := range acting {
		if scope.Level&repository.PermissionLevelCreate == 0 || scope.Level&repository.PermissionLevelUpdate == 0 {
			t.Fatalf("act scope mapped to level %d, want create|update", scope.Level)
		}
	}

	if got := AgentScopesForOAuth([]string{ScopeOffline}); len(got) != 0 {
		t.Fatalf("offline_access must not grant agent scopes, got %v", got)
	}
}

func TestRedirectURIValidation(t *testing.T) {
	registered := []string{"https://client.test/callback"}
	if !RedirectURIMatches(registered, "https://client.test/callback") {
		t.Fatal("exact match rejected")
	}
	for _, candidate := range []string{"https://client.test/callback/extra", "https://client.test/callback?x=1", "https://evil.test/callback", ""} {
		if RedirectURIMatches(registered, candidate) {
			t.Fatalf("%q must not match", candidate)
		}
	}

	valid := []string{"https://client.test/cb", "http://localhost:3000/cb", "http://127.0.0.1/cb"}
	for _, uri := range valid {
		if !ValidRedirectURI(uri) {
			t.Fatalf("%q should be a valid redirect URI", uri)
		}
	}
	invalid := []string{"http://client.test/cb", "https://client.test/cb#fragment", "not-a-url", "ftp://client.test/cb"}
	for _, uri := range invalid {
		if ValidRedirectURI(uri) {
			t.Fatalf("%q should be invalid", uri)
		}
	}
}

func TestOAuthCodeExchangeRotationAndRevocation(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	clientID := uuid.New()
	if _, err := env.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID:           clientID,
		Name:         "Test Client",
		RedirectUris: []byte(`["https://client.test/cb"]`),
		Status:       "approved",
	}); err != nil {
		t.Fatalf("client: %v", err)
	}

	service := Service{Queries: env.Queries}
	verifier := "a-very-long-code-verifier-for-tests-1234567890"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	code, err := service.CreateCode(ctx, env.User.ID, env.Workspace.ID, clientID, "https://client.test/cb", []string{ScopeRead}, challenge, "https://mcp.test")
	if err != nil {
		t.Fatalf("create code: %v", err)
	}

	tokens, err := service.ExchangeCode(ctx, clientID, code, "https://client.test/cb", verifier, "https://mcp.test")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("missing tokens: %+v", tokens)
	}

	// a code is single use
	if _, err := service.ExchangeCode(ctx, clientID, code, "https://client.test/cb", verifier, "https://mcp.test"); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("reused code error = %v, want ErrInvalidGrant", err)
	}

	rotated, err := service.Refresh(ctx, clientID, tokens.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if rotated.RefreshToken == tokens.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}

	// reuse of the rotated token is treated as theft and kills the family
	if _, err := service.Refresh(ctx, clientID, tokens.RefreshToken); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("reused refresh error = %v, want ErrInvalidGrant", err)
	}
	if _, err := service.Refresh(ctx, clientID, rotated.RefreshToken); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("family should be revoked, got %v", err)
	}
}

func TestReconsentNarrowingRevokesOldTokens(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	clientID := uuid.New()
	if _, err := env.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID:           clientID,
		Name:         "Narrowing Client",
		RedirectUris: []byte(`["https://client.test/cb"]`),
		Status:       "approved",
	}); err != nil {
		t.Fatalf("client: %v", err)
	}

	service := Service{Queries: env.Queries}
	verifier := "a-very-long-code-verifier-for-tests-1234567890"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	const redirectURI, resource = "https://client.test/cb", "https://mcp.test"

	exchange := func(scopes []string) Tokens {
		code, err := service.CreateCode(ctx, env.User.ID, env.Workspace.ID, clientID, redirectURI, scopes, challenge, resource)
		if err != nil {
			t.Fatalf("create code: %v", err)
		}
		tokens, err := service.ExchangeCode(ctx, clientID, code, redirectURI, verifier, resource)
		if err != nil {
			t.Fatalf("exchange: %v", err)
		}
		return tokens
	}

	wide := exchange([]string{ScopeRead, ScopeAct})
	narrow := exchange([]string{ScopeRead})

	// narrowing must kill the wider token pair, not just relabel the connection
	if _, err := service.Refresh(ctx, clientID, wide.RefreshToken); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("old refresh token error = %v, want ErrInvalidGrant", err)
	}
	if _, err := service.Refresh(ctx, clientID, narrow.RefreshToken); err != nil {
		t.Fatalf("new refresh token: %v", err)
	}
}
