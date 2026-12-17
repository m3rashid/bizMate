package projects

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
)

func setProjectsTestEnv(t *testing.T) {
	t.Helper()
	original := env.Env
	env.Env = env.Environment{IsProduction: false, CookieDomain: ".example.com"}
	t.Cleanup(func() { env.Env = original })
}

func TestSetupHTTPRegistersRoutesBehindAuth(t *testing.T) {
	setProjectsTestEnv(t)
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/projects", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	projectId := "00000000-0000-0000-0000-000000000002"
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/" + workspaceId + "/projects/all"},
		{http.MethodGet, "/api/" + workspaceId + "/projects/one/" + projectId},
		{http.MethodPost, "/api/" + workspaceId + "/projects/create"},
		{http.MethodPost, "/api/" + workspaceId + "/projects/update"},
		{http.MethodPost, "/api/" + workspaceId + "/projects/delete/" + projectId},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", response.Code)
			}
		})
	}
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
