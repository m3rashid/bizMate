package mcp

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/platform/env"
)

func TestMCPRouteRequiresAuth(t *testing.T) {
	harness.UseTestEnv(t, env.Environment{IsProduction: false, CookieDomain: ".example.com"})
	mux := http.NewServeMux()
	SetupHTTP(mux)
	harness.AssertRoutesUnauthorized(t, mux, "", []harness.Route{
		{Method: http.MethodPost, Path: "/mcp"},
	})
}
