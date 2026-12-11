package forms

import (
	"context"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m, func(env *harness.Env) {
		Setup("/api/:workspaceId/forms", env.App)
	}))
}

// createFormForTest seeds a form owned by the fixture workspace.
func createFormForTest(t *testing.T, env *harness.Env) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	active, anonymous, multiple := true, true, true
	if err := env.Queries.CreateForm(context.Background(), repository.CreateFormParams{
		ID: id, WorkspaceID: env.Workspace.ID, CreatedByID: env.User.ID,
		Title: "Harness form", Description: "handler test",
		Active: &active, SendResponseEmail: &active,
		AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
		FormBody: repository.FormBody{
			{ID: "answer", Name: repository.Input, Props: map[string]interface{}{"name": "answer", "label": "Answer", "required": false, "labelClassName": "", "descriptionText": ""}},
		},
	}); err != nil {
		t.Fatalf("seed form: %v", err)
	}
	return id
}
