package forms

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/mongo"
)

func submitPath(env *harness.Env, formID uuid.UUID) string {
	return fmt.Sprintf("/api/%s/forms/response/%s/submit", env.Workspace.ID, formID)
}

func responseCount(t *testing.T, env *harness.Env, formID uuid.UUID) int64 {
	t.Helper()
	count, err := repository.GetFormResponsesCount(context.Background(), env.Mongo, repository.GetFormResponsesCountParams{
		FormID: formID, WorkspaceID: env.Workspace.ID,
	})
	if err != nil {
		t.Fatalf("count responses: %v", err)
	}
	return count
}

// withRecheck swaps the post-save form re-check for one request, then restores it.
func withRecheck(t *testing.T, check func() error) {
	t.Helper()
	original := getFormForResponseRecheck
	getFormForResponseRecheck = func(context.Context, *repository.Queries, repository.Form) error { return check() }
	t.Cleanup(func() { getFormForResponseRecheck = original })
}

// A response that Mongo stored must not be reported as failed when the
// post-save re-check hits a database error: the user would retry into a
// duplicate (MD-93).
func TestSavedResponseSurvivesAFailedRecheck(t *testing.T) {
	env := harness.Require(t)
	formID := createFormForTest(t, env)
	withRecheck(t, func() error { return errors.New("injected postgres error") })

	res := env.Post(t, submitPath(env, formID), map[string]any{"response": map[string]any{"answer": "saved"}})
	if res.Status != http.StatusCreated {
		t.Fatalf("saved response with a failed re-check = %d, want 201 (%s)", res.Status, res.Raw)
	}
	if count := responseCount(t, env, formID); count != 1 {
		t.Fatalf("stored responses = %d, want 1", count)
	}
}

// A submission that lands after its form was deleted is removed by the
// idempotent purge and the caller is told the form is gone (MD-84).
func TestRacedResponseIsRemovedWhenTheFormIsGone(t *testing.T) {
	env := harness.Require(t)
	formID := createFormForTest(t, env)
	if _, err := repository.CreateFormResponse(context.Background(), env.Mongo, repository.CreateFormResponseParams{
		FormID: formID, WorkspaceID: env.Workspace.ID, CreatedByID: env.User.ID,
		Response: map[string]interface{}{"answer": "late"},
	}); err != nil {
		t.Fatalf("seed late response: %v", err)
	}
	withRecheck(t, func() error { return pgx.ErrNoRows })

	res := env.Post(t, submitPath(env, formID), map[string]any{"response": map[string]any{"answer": "raced"}})
	if res.Status != http.StatusNotFound {
		t.Fatalf("response for a deleted form = %d, want 404 (%s)", res.Status, res.Raw)
	}
	if count := responseCount(t, env, formID); count != 0 {
		t.Fatalf("responses left after the cleanup = %d, want 0", count)
	}
}

// A failed Mongo purge is reported as a failure, and retrying the same delete
// finishes the cleanup (MD-77).
func TestFailedResponsePurgeIsReportedAndRetryable(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	formID := createFormForTest(t, env)
	if _, err := repository.CreateFormResponse(ctx, env.Mongo, repository.CreateFormResponseParams{
		FormID: formID, WorkspaceID: env.Workspace.ID, CreatedByID: env.User.ID,
		Response: map[string]interface{}{"answer": "to purge"},
	}); err != nil {
		t.Fatalf("seed response: %v", err)
	}

	collection := repository.FORM_RESPONSES_COLLECTION_NAME
	restore := func() {
		if err := env.Mongo.Collection(collection).Drop(ctx); err != nil {
			t.Fatalf("drop injected view: %v", err)
		}
		if err := env.Mongo.CreateCollection(ctx, collection); err != nil {
			t.Fatalf("recreate responses collection: %v", err)
		}
		if err := repository.CreateMongoCollectionIndices(ctx, env.Mongo); err != nil {
			t.Fatalf("recreate indices: %v", err)
		}
	}
	// a view accepts no writes, so the purge fails like a broken Mongo would
	if err := env.Mongo.Collection(collection).Drop(ctx); err != nil {
		t.Fatalf("drop responses collection: %v", err)
	}
	if err := env.Mongo.CreateView(ctx, collection, "missing_source", mongo.Pipeline{}); err != nil {
		t.Fatalf("create injected view: %v", err)
	}

	res := env.Post(t, fmt.Sprintf("/api/%s/forms/delete/%s", env.Workspace.ID, formID), nil)
	if res.Status != http.StatusInternalServerError {
		restore()
		t.Fatalf("delete with a failing purge = %d, want 500 (%s)", res.Status, res.Raw)
	}

	restore()
	retry := env.Post(t, fmt.Sprintf("/api/%s/forms/delete/%s", env.Workspace.ID, formID), nil)
	if retry.Status != http.StatusOK {
		t.Fatalf("retried delete = %d, want 200 (%s)", retry.Status, retry.Raw)
	}
	if count := responseCount(t, env, formID); count != 0 {
		t.Fatalf("responses after the retried delete = %d, want 0", count)
	}
}
