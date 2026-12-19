package agents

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
	SetupHTTP("/api/{workspaceId}/agents", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/agents", []harness.Route{
		{Method: http.MethodPost, Path: "/create"},
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/one/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/one/00000000-0000-0000-0000-000000000002/status"},
		{Method: http.MethodPost, Path: "/one/00000000-0000-0000-0000-000000000002/approval-policy"},
		{Method: http.MethodPost, Path: "/one/00000000-0000-0000-0000-000000000002/runs"},
		{Method: http.MethodGet, Path: "/one/00000000-0000-0000-0000-000000000002/runs"},
		{Method: http.MethodGet, Path: "/runs/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodGet, Path: "/runs/00000000-0000-0000-0000-000000000002/stream"},
		{Method: http.MethodPost, Path: "/runs/00000000-0000-0000-0000-000000000002/cancel"},
		{Method: http.MethodGet, Path: "/approvals/all"},
		{Method: http.MethodGet, Path: "/approvals/one/00000000-0000-0000-0000-000000000002"},
		{Method: http.MethodPost, Path: "/approvals/one/00000000-0000-0000-0000-000000000002/decide"},
		{Method: http.MethodPost, Path: "/actions/one/00000000-0000-0000-0000-000000000002/undo"},
		{Method: http.MethodPost, Path: "/runs/00000000-0000-0000-0000-000000000002/undo"},
		{Method: http.MethodPost, Path: "/one/00000000-0000-0000-0000-000000000002/schedules"},
		{Method: http.MethodGet, Path: "/one/00000000-0000-0000-0000-000000000002/schedules"},
		{Method: http.MethodPost, Path: "/one/00000000-0000-0000-0000-000000000002/schedules/00000000-0000-0000-0000-000000000002/delete"},
		{Method: http.MethodGet, Path: "/connections/all"},
		{Method: http.MethodPost, Path: "/connections/one/00000000-0000-0000-0000-000000000002/revoke"},
		{Method: http.MethodPost, Path: "/connections/one/00000000-0000-0000-0000-000000000002/approve"},
		{Method: http.MethodGet, Path: "/usage"},
		{Method: http.MethodPost, Path: "/usage/allowance"},
		{Method: http.MethodPost, Path: "/usage/request"},
		{Method: http.MethodGet, Path: "/settings/clients"},
		{Method: http.MethodPost, Path: "/settings/clients/allow"},
		{Method: http.MethodPost, Path: "/settings/clients/remove"},
		{Method: http.MethodPost, Path: "/settings/clients/00000000-0000-0000-0000-000000000002/approve"},
		{Method: http.MethodPost, Path: "/settings/clients/00000000-0000-0000-0000-000000000002/reject"},
		{Method: http.MethodGet, Path: "/settings/policy"},
		{Method: http.MethodPost, Path: "/settings/policy"},
	})
}
