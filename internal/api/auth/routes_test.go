package auth

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/platform/env"
)

// Every route registered under /api/auth must reject an unauthenticated request, except the public
// ones (login, register, logout, password recovery, verification, passkey/2FA login steps, OAuth
// redirects, public config and the workspace existence check), exercised by their own tests.
func TestSetupHTTPRoutesBehindAuth(t *testing.T) {
	harness.UseTestEnv(t, env.Environment{IsProduction: false, CookieDomain: ".example.com"})
	mux := http.NewServeMux()
	SetupHTTP("/api/auth", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	harness.AssertRoutesUnauthorized(t, mux, "/api/auth", []harness.Route{
		{Method: http.MethodGet, Path: "/user"},
		{Method: http.MethodGet, Path: "/check"},
		{Method: http.MethodGet, Path: "/workspaces"},
		{Method: http.MethodPost, Path: "/workspaces/create"},
		{Method: http.MethodGet, Path: "/account"},
		{Method: http.MethodPost, Path: "/account/profile"},
		{Method: http.MethodPost, Path: "/account/password"},
		{Method: http.MethodPost, Path: "/account/email"},
		{Method: http.MethodPost, Path: "/account/delete"},
		{Method: http.MethodGet, Path: "/account/sessions"},
		{Method: http.MethodGet, Path: "/account/security-activity"},
		{Method: http.MethodPost, Path: "/account/sessions/revoke"},
		{Method: http.MethodPost, Path: "/account/2fa/setup"},
		{Method: http.MethodPost, Path: "/account/2fa/enable"},
		{Method: http.MethodPost, Path: "/account/2fa/disable"},
		{Method: http.MethodPost, Path: "/account/2fa/recovery-codes"},
		{Method: http.MethodGet, Path: "/account/passkeys"},
		{Method: http.MethodPost, Path: "/account/passkeys/register/begin"},
		{Method: http.MethodPost, Path: "/account/passkeys/register/finish"},
		{Method: http.MethodPost, Path: "/account/passkeys/delete"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/workspace/update"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/workspace/delete"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/workspace/transfer-ownership"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/workspace/leave"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/remove-user"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/invites/send"},
		{Method: http.MethodPost, Path: "/" + workspaceId + "/invites/revoke"},
		{Method: http.MethodGet, Path: "/" + workspaceId + "/invites"},
		{Method: http.MethodPost, Path: "/invites/respond"},
		{Method: http.MethodGet, Path: "/invites/all"},
		{Method: http.MethodGet, Path: "/" + workspaceId + "/users/all"},
		{Method: http.MethodGet, Path: "/" + workspaceId + "/members"},
	})
}
