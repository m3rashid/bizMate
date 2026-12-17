package agents

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

// TestFormToolsCoverTheHumanSurface walks the form capabilities a human has in the
// app: create, update settings, update fields, publish/unpublish, review responses
// and notes, and delete with its cascade.
func TestFormToolsCoverTheHumanSurface(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	toolEnv := ToolEnv{Actor: permissionservice.Actor{UserID: env.User.ID, WorkspaceID: env.Workspace.ID}, Queries: env.Queries}
	registry := DefaultRegistry()

	invoke := func(name, input string) ToolResult {
		t.Helper()
		result, err := registry.Invoke(ctx, toolEnv, name, json.RawMessage(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}

	created := invoke("forms.create", `{"title":"Onboarding survey","form_body":[{"id":"el-1","name":"input","props":{"name":"full_name","label":"Full name"}}]}`)
	formID := created.Data.(map[string]string)["id"]
	if form, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID}); err != nil || form.Active == nil || *form.Active {
		t.Fatalf("created form = %+v, err = %v; a new form must start inactive", form, err)
	}

	invoke("forms.update", `{"form_id":"`+formID+`","title":"Onboarding survey v2"}`)
	invoke("forms.update_body", `{"form_id":"`+formID+`","form_body":[{"id":"el-2","name":"input","props":{"name":"email","label":"Email"}}]}`)
	invoke("forms.publish", `{"form_id":"`+formID+`"}`)
	form, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID})
	if err != nil {
		t.Fatalf("load form: %v", err)
	}
	if form.Title != "Onboarding survey v2" || form.Active == nil || !*form.Active || len(form.FormBody) != 1 || form.FormBody[0].Props["name"] != "email" {
		t.Fatalf("form after updates = %+v", form)
	}

	// settings updates must not flip activation: that stays on publish/unpublish
	invoke("forms.unpublish", `{"form_id":"`+formID+`"}`)
	invoke("forms.update", `{"form_id":"`+formID+`","description":"annual"}`)
	if form, err = env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID}); err != nil || form.Active == nil || *form.Active {
		t.Fatalf("update reactivated the form: %+v, err = %v", form, err)
	}

	responseID := uuid.Must(uuid.NewV7())
	if _, err := repository.CreateFormResponse(ctx, env.Queries, repository.CreateFormResponseParams{
		ID: responseID, FormID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID,
		CreatedByID: env.User.ID, Response: map[string]interface{}{"email": "ada@example.test"},
	}); err != nil {
		t.Fatalf("seed response: %v", err)
	}

	if count := invoke("forms.responses.count", `{"form_id":"`+formID+`"}`).Data.(int64); count != 1 {
		t.Fatalf("response count = %d, want 1", count)
	}
	listed := invoke("forms.responses.list", `{"form_id":"`+formID+`","search":"ada","status":"new"}`).Data.([]repository.FormResponseView)
	if len(listed) != 1 || listed[0].ID != responseID {
		t.Fatalf("filtered responses = %+v, want only %s", listed, responseID)
	}
	if got := invoke("forms.responses.get", `{"form_id":"`+formID+`","response_id":"`+responseID.String()+`"}`).Data.(repository.FormResponseView); got.ID != responseID {
		t.Fatalf("get response = %+v", got)
	}
	invoke("forms.responses.update", `{"form_id":"`+formID+`","response_id":"`+responseID.String()+`","status":"reviewed"}`)
	noteID := invoke("forms.responses.notes.add", `{"form_id":"`+formID+`","response_id":"`+responseID.String()+`","note":"looks good"}`).Data.(map[string]string)["id"]
	invoke("forms.responses.notes.remove", `{"form_id":"`+formID+`","response_id":"`+responseID.String()+`","note_id":"`+noteID+`"}`)

	response, err := repository.GetFormResponseById(ctx, env.Queries, repository.FormResponseRefParams{
		ResponseID: responseID, FormID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID,
	})
	if err != nil || response.Status != "reviewed" || len(response.Notes) != 0 {
		t.Fatalf("response after review = %+v, err = %v", response, err)
	}

	invoke("forms.responses.delete", `{"form_id":"`+formID+`","response_id":"`+responseID.String()+`"}`)
	if count := invoke("forms.responses.count", `{"form_id":"`+formID+`"}`).Data.(int64); count != 0 {
		t.Fatalf("response count after delete = %d, want 0", count)
	}

	// a response left on the form is purged by the form delete cascade
	if _, err := repository.CreateFormResponse(ctx, env.Queries, repository.CreateFormResponseParams{
		ID: uuid.Must(uuid.NewV7()), FormID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID,
		CreatedByID: env.User.ID, Response: map[string]interface{}{"email": "left@example.test"},
	}); err != nil {
		t.Fatalf("seed second response: %v", err)
	}
	invoke("forms.delete", `{"form_id":"`+formID+`"}`)
	if _, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: uuid.MustParse(formID), WorkspaceID: env.Workspace.ID}); err == nil {
		t.Fatal("form still readable after delete")
	}
	var left int
	if err := env.Pool.QueryRow(ctx, `select count(*) from form_responses where form_id = $1`, formID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("responses left after form delete = %d, err = %v", left, err)
	}
}

// TestFormToolsRespectPermissions: a member without the form permission is denied
// exactly like the corresponding HTTP route.
func TestFormToolsRespectPermissions(t *testing.T) {
	env := harness.Require(t)
	member := env.AddMember(t, "No form permissions")
	toolEnv := ToolEnv{Actor: permissionservice.Actor{UserID: member.User.ID, WorkspaceID: env.Workspace.ID}, Queries: env.Queries}

	_, err := DefaultRegistry().Invoke(context.Background(), toolEnv, "forms.create",
		json.RawMessage(`{"title":"Denied form","form_body":[{"id":"el-1","name":"input","props":{"name":"full_name"}}]}`))
	var denied *DeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("err = %v, want DeniedError", err)
	}
}
