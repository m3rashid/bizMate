package tasks

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/platform/env"
)

func TestSetupHTTPRegistersRoutesBehindAuth(t *testing.T) {
	harness.UseTestEnv(t, env.Environment{IsProduction: false, CookieDomain: ".example.com"})

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/tasks", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	taskId := "00000000-0000-0000-0000-000000000002"
	attachmentId := "00000000-0000-0000-0000-000000000003"
	commentId := "00000000-0000-0000-0000-000000000004"
	itemId := "00000000-0000-0000-0000-000000000005"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/tasks", []harness.Route{
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/one/" + taskId},
		{Method: http.MethodGet, Path: "/labels/all"},
		{Method: http.MethodGet, Path: "/meta/members"},
		{Method: http.MethodGet, Path: "/views/all"},
		{Method: http.MethodPost, Path: "/views/create"},
		{Method: http.MethodPost, Path: "/views/delete"},
		{Method: http.MethodPost, Path: "/bulk"},
		{Method: http.MethodPost, Path: "/bulk-delete"},
		{Method: http.MethodGet, Path: "/export"},
		{Method: http.MethodPost, Path: "/import"},
		{Method: http.MethodPost, Path: "/create"},
		{Method: http.MethodPost, Path: "/update"},
		{Method: http.MethodPost, Path: "/delete/" + taskId},
		{Method: http.MethodPost, Path: "/labels/create"},
		{Method: http.MethodPost, Path: "/labels/delete"},
		{Method: http.MethodPost, Path: "/" + taskId + "/status"},
		{Method: http.MethodPost, Path: "/" + taskId + "/comments"},
		{Method: http.MethodPost, Path: "/" + taskId + "/comments/" + commentId + "/delete"},
		{Method: http.MethodPost, Path: "/" + taskId + "/checklist"},
		{Method: http.MethodPost, Path: "/" + taskId + "/checklist/" + itemId + "/update"},
		{Method: http.MethodPost, Path: "/" + taskId + "/checklist/" + itemId + "/delete"},
		{Method: http.MethodPost, Path: "/" + taskId + "/attachments/upload-url"},
		{Method: http.MethodPost, Path: "/" + taskId + "/attachments"},
		{Method: http.MethodGet, Path: "/" + taskId + "/attachments/" + attachmentId + "/download"},
		{Method: http.MethodGet, Path: "/" + taskId + "/attachments/" + attachmentId + "/thumbnail"},
		{Method: http.MethodPost, Path: "/" + taskId + "/attachments/" + attachmentId + "/delete"},
	})
}
