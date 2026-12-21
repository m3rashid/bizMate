package permissions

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
	SetupHTTP("/api/{workspaceId}/permissions", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/permissions", []harness.Route{
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/user-roles/00000000-0000-0000-0000-000000000002/all"},
		{Method: http.MethodGet, Path: "/user-bare-permissions/00000000-0000-0000-0000-000000000002/all"},
		{Method: http.MethodGet, Path: "/roles/all"},
		{Method: http.MethodGet, Path: "/roles/one/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/roles/create"},
		{Method: http.MethodPost, Path: "/roles/update"},
		{Method: http.MethodPost, Path: "/roles/delete"},
		{Method: http.MethodPost, Path: "/roles/add-user"},
		{Method: http.MethodPost, Path: "/roles/remove-user"},
		{Method: http.MethodPost, Path: "/add-bare-permission"},
		{Method: http.MethodPost, Path: "/remove-bare-permission"},
	})
}
