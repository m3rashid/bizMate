package tasks

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
)

// The HTTP update path must use the same service rules as the agent tools: status applies,
// assignees are replaced, and the status route keeps working.
func TestTaskUpdateAppliesStatusAndAssignees(t *testing.T) {
	env := harness.Require(t)

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/tasks", mux)
	route := "/api/" + env.Workspace.ID.String() + "/tasks"

	created := post(t, mux, env, route+"/create", map[string]any{"title": "Update path task"})
	if created.Status != http.StatusOK && created.Status != http.StatusCreated {
		t.Fatalf("create status = %d: %s", created.Status, created.Raw)
	}
	taskData, _ := created.Body["data"].(map[string]any)
	taskID, _ := taskData["id"].(string)
	if taskID == "" {
		t.Fatalf("create response missing task id: %s", created.Raw)
	}

	updated := post(t, mux, env, route+"/update", map[string]any{
		"id":        taskID,
		"title":     "Update path task v2",
		"status":    "in_progress",
		"priority":  2,
		"assignees": []string{env.User.ID.String()},
	})
	if updated.Status != http.StatusOK {
		t.Fatalf("update status = %d: %s", updated.Status, updated.Raw)
	}

	detail := get(t, mux, env, route+"/one/"+taskID)
	if detail.Status != http.StatusOK {
		t.Fatalf("get status = %d: %s", detail.Status, detail.Raw)
	}
	data, _ := detail.Body["data"].(map[string]any)
	if data["title"] != "Update path task v2" {
		t.Fatalf("title = %v, want the updated one: %s", data["title"], detail.Raw)
	}
	if data["status"] != "in_progress" {
		t.Fatalf("status = %v, want in_progress: %s", data["status"], detail.Raw)
	}
	assignees, _ := data["assignees"].([]any)
	if len(assignees) != 1 {
		t.Fatalf("assignees = %v, want the one assigned user: %s", assignees, detail.Raw)
	}

	statusChanged := post(t, mux, env, route+"/"+taskID+"/status", map[string]any{"status": "done"})
	if statusChanged.Status != http.StatusOK {
		t.Fatalf("status route = %d: %s", statusChanged.Status, statusChanged.Raw)
	}
	detail = get(t, mux, env, route+"/one/"+taskID)
	data, _ = detail.Body["data"].(map[string]any)
	if data["status"] != "done" {
		t.Fatalf("status = %v, want done: %s", data["status"], detail.Raw)
	}
}
