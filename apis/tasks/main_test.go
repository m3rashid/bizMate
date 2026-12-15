package tasks

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/utils"
)

func TestSetupHTTPRegistersRoutesBehindAuth(t *testing.T) {
	original := utils.Env
	isProduction := false
	utils.Env = utils.Environment{IsProduction: &isProduction, CookieDomain: ".example.com"}
	t.Cleanup(func() { utils.Env = original })

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/tasks", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	taskId := "00000000-0000-0000-0000-000000000002"
	attachmentId := "00000000-0000-0000-0000-000000000003"
	commentId := "00000000-0000-0000-0000-000000000004"
	itemId := "00000000-0000-0000-0000-000000000005"
	base := "/api/" + workspaceId + "/tasks"
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/all"},
		{http.MethodGet, "/one/" + taskId},
		{http.MethodGet, "/labels/all"},
		{http.MethodGet, "/meta/members"},
		{http.MethodGet, "/views/all"},
		{http.MethodPost, "/views/create"},
		{http.MethodPost, "/views/delete"},
		{http.MethodPost, "/bulk"},
		{http.MethodPost, "/bulk-delete"},
		{http.MethodGet, "/export"},
		{http.MethodPost, "/import"},
		{http.MethodPost, "/create"},
		{http.MethodPost, "/update"},
		{http.MethodPost, "/delete/" + taskId},
		{http.MethodPost, "/labels/create"},
		{http.MethodPost, "/labels/delete"},
		{http.MethodPost, "/" + taskId + "/status"},
		{http.MethodPost, "/" + taskId + "/comments"},
		{http.MethodPost, "/" + taskId + "/comments/" + commentId + "/delete"},
		{http.MethodPost, "/" + taskId + "/checklist"},
		{http.MethodPost, "/" + taskId + "/checklist/" + itemId + "/update"},
		{http.MethodPost, "/" + taskId + "/checklist/" + itemId + "/delete"},
		{http.MethodPost, "/" + taskId + "/attachments/upload-url"},
		{http.MethodPost, "/" + taskId + "/attachments"},
		{http.MethodGet, "/" + taskId + "/attachments/" + attachmentId + "/download"},
		{http.MethodGet, "/" + taskId + "/attachments/" + attachmentId + "/thumbnail"},
		{http.MethodPost, "/" + taskId + "/attachments/" + attachmentId + "/delete"},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(tc.method, base+tc.path, nil))
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", response.Code)
			}
		})
	}
}
