package tasks

import (
	"net/http"
	"testing"

	"bizMate/infra/test/harness"

	"github.com/google/uuid"
)

// A task must never reference a project outside the workspace: the write is
// refused instead of storing a cross-tenant id.
func TestTaskProjectMustBelongToWorkspace(t *testing.T) {
	env := harness.Require(t)

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/tasks", mux)
	route := "/api/" + env.Workspace.ID.String() + "/tasks"

	foreignProject := uuid.New()
	created := post(t, mux, env, route+"/create", map[string]any{
		"title":      "task for a foreign project",
		"project_id": foreignProject.String(),
	})
	if created.Status != http.StatusBadRequest {
		t.Fatalf("create with a foreign project = %d, want 400: %s", created.Status, created.Raw)
	}
}
