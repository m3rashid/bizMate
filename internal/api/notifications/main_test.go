package notifications

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/platform/env"
)

// Every route registered under the workspace prefix must reject a request without credentials.
func TestSetupHTTPRegistersRoutesBehindAuth(t *testing.T) {
	harness.UseTestEnv(t, env.Environment{IsProduction: false, CookieDomain: ".example.com"})
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/notifications", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/notifications", []harness.Route{
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/unread-count"},
		{Method: http.MethodGet, Path: "/preferences"},
		{Method: http.MethodPost, Path: "/preferences"},
		{Method: http.MethodPost, Path: "/read-all"},
		{Method: http.MethodPost, Path: "/00000000-0000-0000-0000-000000000002/read"},
	})
}
