package projects

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
)

func TestSetupHTTPRegistersRoutesBehindAuth(t *testing.T) {
	harness.UseTestEnv(t, env.Environment{IsProduction: false, CookieDomain: ".example.com"})
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/projects", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	projectId := "00000000-0000-0000-0000-000000000002"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/projects", []harness.Route{
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/one/" + projectId},
		{Method: http.MethodPost, Path: "/create"},
		{Method: http.MethodPost, Path: "/update"},
		{Method: http.MethodPost, Path: "/delete/" + projectId},
	})
}

func TestParsePaginationQuery(t *testing.T) {
	cases := []struct {
		query string
		page  int32
		limit int32
	}{
		{"", 1, 10},
		{"?page=3&limit=25", 3, 25},
		{"?page=0&limit=0", 1, 10},
		{"?limit=500", 1, 100},
		{"?page=abc&limit=xyz", 1, 10},
	}

	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			pgRes := httpx.PaginationResponse[contracts.Project]{}
			pgRes.ParseQueryHTTP(httptest.NewRequest(http.MethodGet, "/projects"+tc.query, nil), 100)
			if pgRes.Page != tc.page || pgRes.Limit != tc.limit {
				t.Fatalf("page/limit = %d/%d, want %d/%d", pgRes.Page, pgRes.Limit, tc.page, tc.limit)
			}
		})
	}
}
