package oauth

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/platform/env"
)

// The consent endpoints require a logged-in user; metadata, token, register and revoke are public by design.
func TestSetupHTTPAuthorizeRoutesBehindAuth(t *testing.T) {
	harness.UseTestEnv(t, env.Environment{IsProduction: false, CookieDomain: ".example.com"})
	mux := http.NewServeMux()
	SetupHTTP(mux)

	harness.AssertRoutesUnauthorized(t, mux, "", []harness.Route{
		{Method: http.MethodGet, Path: "/api/oauth/authorize"},
		{Method: http.MethodPost, Path: "/api/oauth/authorize"},
	})
}
