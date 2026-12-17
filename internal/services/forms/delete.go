package forms

import (
	"context"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/storage"

	"github.com/google/uuid"
)

// PurgeFormResponses deletes every response of a form; injectable so tests can fail it.
type PurgeFormResponses func(context.Context, *repository.Queries, repository.GetAllFormResponsesParams) error

// DeleteForm removes a form and everything that belongs to it, shared by the HTTP
// handler and the agent tool. The form is soft-deleted first so late submissions
// stop; a purge error is returned for the caller to retry, and the asset, draft and
// view cleanup after it stays best-effort because the form row is already gone.
func DeleteForm(ctx context.Context, queries *repository.Queries, workspaceID, formID uuid.UUID, purge PurgeFormResponses) error {
	// read the body before the soft delete: afterwards the purged responses are the only link to their assets
	form, _ := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: workspaceID})
	if err := queries.DeleteForm(ctx, repository.DeleteFormParams{ID: formID, WorkspaceID: workspaceID}); err != nil {
		return err
	}

	assets := map[uuid.UUID]bool{}
	if err := repository.ForEachFormResponse(ctx, queries, repository.GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceID}, func(response repository.FormResponseView) error {
		for _, id := range ResponseAssetIDs(form.FormBody, response.Response) {
			assets[id] = true
		}
		return nil
	}); err != nil {
		return err
	}

	if err := purge(ctx, queries, repository.GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceID}); err != nil {
		return err
	}

	// assets are generic uploads: delete the ones the purged responses referenced, row and S3 object together
	for id := range assets {
		asset, err := queries.GetAsset(ctx, repository.GetAssetParams{ID: id, WorkspaceID: workspaceID})
		if err != nil {
			continue
		}
		if err := storage.Delete(ctx, queries, asset); err != nil {
			go jobs.LogError("delete_form", "", workspaceID, repository.FormObjectType, repository.LogData{"error": "cascade delete of asset failed: " + err.Error(), "formId": formID.String(), "assetId": id.String()})
		}
	}

	// Mongo cleanup is best-effort: the form is already deleted in Postgres, so a failure here must not report an error
	if mongoDb, err := dbx.GetMongoDB(); err == nil {
		if err := mongostore.DeleteFormDraftsByFormId(ctx, mongoDb, repository.GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceID}); err != nil {
			go jobs.LogError("delete_form", "", workspaceID, repository.FormObjectType, repository.LogData{"error": "cascade delete of drafts failed: " + err.Error(), "formId": formID.String()})
		}
		if err := mongostore.DeleteFormViewsByFormId(ctx, mongoDb, formID); err != nil {
			go jobs.LogError("delete_form", "", workspaceID, repository.FormObjectType, repository.LogData{"error": "cascade delete of views failed: " + err.Error(), "formId": formID.String()})
		}
	}
	return nil
}
