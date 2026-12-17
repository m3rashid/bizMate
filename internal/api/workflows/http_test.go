package workflows

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/httpx"
)

func TestSetupHTTPRegistersEveryRoute(t *testing.T) {
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/workflows", mux)

	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/ws/workflows/all"},
		{http.MethodGet, "/api/ws/workflows/meta"},
		{http.MethodGet, "/api/ws/workflows/one/wf"},
		{http.MethodPost, "/api/ws/workflows/create"},
		{http.MethodPost, "/api/ws/workflows/update"},
		{http.MethodPost, "/api/ws/workflows/delete/wf"},
		{http.MethodPost, "/api/ws/workflows/wf/run"},
		{http.MethodPost, "/api/ws/workflows/test"},
		{http.MethodGet, "/api/ws/workflows/runs/all"},
		{http.MethodGet, "/api/ws/workflows/runs/one/run"},
		{http.MethodPost, "/api/ws/workflows/runs/run/retry"},
		{http.MethodPost, "/api/ws/workflows/runs/run/cancel"},
		{http.MethodPost, "/api/ws/workflows/runs/run/nodes/node/retry"},
		{http.MethodGet, "/api/ws/workflows/runs/one/run/nodes"},
		{http.MethodGet, "/api/ws/workflows/templates/all"},
		{http.MethodGet, "/api/ws/workflows/analytics/all"},
		{http.MethodPost, "/api/ws/workflows/wf/draft"},
		{http.MethodPost, "/api/ws/workflows/wf/publish"},
		{http.MethodGet, "/api/ws/workflows/wf/versions"},
		{http.MethodPost, "/api/ws/workflows/wf/versions/v/rollback"},
		{http.MethodPost, "/api/ws/workflows/templates/t/create"},
	}
	for _, route := range routes {
		request := httptest.NewRequest(route.method, route.path, nil)
		if _, pattern := mux.Handler(request); pattern == "" {
			t.Errorf("%s %s is not registered", route.method, route.path)
		}
	}
}

func TestGetWorkflowMetaHTTP(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/ws/workflows/meta", nil)
	httpx.Handler(getWorkflowMeta).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var payload contracts.ApiResponse[contracts.WorkflowMeta]
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON %q: %v", response.Body.String(), err)
	}
	if !payload.Success || len(payload.Data.Triggers) == 0 || len(payload.Data.Actions) == 0 {
		t.Fatalf("unexpected meta payload: %+v", payload)
	}
}

func TestListTemplatesHTTP(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/ws/workflows/templates/all", nil)
	httpx.Handler(listTemplates).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var payload contracts.ApiResponse[[]contracts.WorkflowTemplate]
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON %q: %v", response.Body.String(), err)
	}
	if !payload.Success || len(payload.Data) == 0 {
		t.Fatalf("unexpected templates payload: %+v", payload)
	}
}

func TestTestWorkflowHTTP(t *testing.T) {
	t.Run("invalid body", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{`))
		httpx.Handler(testWorkflow).ServeHTTP(response, request)

		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})

	t.Run("valid definition", func(t *testing.T) {
		body := `{"trigger_type":"manual","actions":[{"type":"notify","config":{"title":"t"}}]}`
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
		httpx.Handler(testWorkflow).ServeHTTP(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
		}
	})
}

func TestWorkflowHandlersRejectBeforeTouchingDB(t *testing.T) {
	t.Run("list without workspace", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		httpx.Handler(listWorkflows).ServeHTTP(response, request)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
		}
	})

	t.Run("invalid workflow id", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.SetPathValue("workflowId", "not-a-uuid")
		httpx.Handler(getWorkflow).ServeHTTP(response, request)

		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})
}

func TestParsePaginationQuery(t *testing.T) {
	tests := []struct {
		query     string
		wantPage  int32
		wantLimit int32
	}{
		{"", 1, 10},
		{"?page=2&limit=20", 2, 20},
		{"?limit=500", 1, 50},
		{"?page=abc&limit=xyz", 1, 10},
	}
	for _, test := range tests {
		request := httptest.NewRequest(http.MethodGet, "/"+test.query, nil)
		page, limit := httpx.ParsePagination(request, 50)
		if page != test.wantPage || limit != test.wantLimit {
			t.Errorf("%q = page %d limit %d, want page %d limit %d", test.query, page, limit, test.wantPage, test.wantLimit)
		}
	}
}
