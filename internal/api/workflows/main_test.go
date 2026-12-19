package workflows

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
	SetupHTTP("/api/{workspaceId}/workflows", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/workflows", []harness.Route{
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/meta"},
		{Method: http.MethodGet, Path: "/00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/create"},
		{Method: http.MethodPost, Path: "/update"},
		{Method: http.MethodPost, Path: "/delete/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/test"},
		{Method: http.MethodGet, Path: "/runs/all"},
		{Method: http.MethodGet, Path: "/runs/one/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/runs/00000000-0000-0000-0000-000000000002/retry"},
		{Method: http.MethodPost, Path: "/runs/00000000-0000-0000-0000-000000000002/cancel"},
		{Method: http.MethodPost, Path: "/runs/00000000-0000-0000-0000-000000000002/nodes/00000000-0000-0000-0000-000000000002/retry"},
		{Method: http.MethodGet, Path: "/runs/one/00000000-0000-0000-0000-000000000002/nodes"},
		{Method: http.MethodGet, Path: "/templates/all"},
		{Method: http.MethodGet, Path: "/analytics/all"},
		{Method: http.MethodPost, Path: "/00000000-0000-0000-0000-000000000002/versions/00000000-0000-0000-0000-000000000002/rollback"},
		{Method: http.MethodPost, Path: "/templates/00000000-0000-0000-0000-000000000002/create"},
	})
}
