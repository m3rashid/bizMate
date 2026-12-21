package forms

import (
	"context"
	"errors"
	"strings"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/platform/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CreateFormResponseCode is the activity-log code shared by the service and the HTTP handler.
const CreateFormResponseCode = "create_form_response"

// SubmitErrorCode is a transport-neutral failure reason; the HTTP layer maps it to a status and message.
type SubmitErrorCode string

const (
	SubmitFormNotFound    SubmitErrorCode = "form_not_found"
	SubmitFormInactive    SubmitErrorCode = "form_inactive"
	SubmitFormClosed      SubmitErrorCode = "form_closed"
	SubmitUnauthorized    SubmitErrorCode = "unauthorized"
	SubmitInvalidResponse SubmitErrorCode = "invalid_responses"
	SubmitUnknownFile     SubmitErrorCode = "unknown_file"
	SubmitResponseMissing SubmitErrorCode = "response_not_found"
	SubmitAlreadyAnswered SubmitErrorCode = "already_responded"
	SubmitNoResponsesLeft SubmitErrorCode = "no_responses_left"
	SubmitEmailRequired   SubmitErrorCode = "email_required"
	SubmitSaveFailed      SubmitErrorCode = "save_failed"
)

// SubmitError carries the stable code plus an optional already-localized detail (validation messages).
type SubmitError struct {
	Code    SubmitErrorCode
	Message string
}

func (e *SubmitError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return string(e.Code)
}

// SubmitInput is one public form submission: the handler parsed it, the service owns the rules.
type SubmitInput struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	UserEmail   string
	DeviceIP    string
	DraftKey    string
	Lang        string
	Responses   map[string]interface{}
	// Recheck verifies the form still exists after the save; tests inject failures. Nil reads the repository.
	Recheck func(context.Context, *repository.Queries, repository.Form) error
}

// SubmitResult tells the transport what was stored and whether it updated an earlier answer.
type SubmitResult struct {
	ResponseID uuid.UUID
	Updated    bool
}

func defaultRecheck(ctx context.Context, queries *repository.Queries, form repository.Form) error {
	_, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: form.ID, WorkspaceID: form.WorkspaceID})
	return err
}

// SubmitResponse stores a public form answer: validate, enforce quotas, persist, attach files, then fan out.
// It never writes HTTP: every failure is a SubmitError or a plain error the handler maps.
func SubmitResponse(ctx context.Context, queries *repository.Queries, input SubmitInput) (SubmitResult, error) {
	form, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: input.FormID, WorkspaceID: input.WorkspaceID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SubmitResult{}, &SubmitError{Code: SubmitFormNotFound}
		}
		return SubmitResult{}, err
	}
	if form.Active == nil || !*form.Active {
		return SubmitResult{}, &SubmitError{Code: SubmitFormInactive}
	}
	if form.ClosesAt.Valid && time.Now().After(form.ClosesAt.Time) {
		return SubmitResult{}, &SubmitError{Code: SubmitFormClosed}
	}
	if (form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses) && input.UserID == uuid.Nil {
		return SubmitResult{}, &SubmitError{Code: SubmitUnauthorized}
	}

	if validationErrors := ValidateFormResponses(input.Lang, form.FormBody, input.Responses); len(validationErrors) > 0 {
		return SubmitResult{}, &SubmitError{Code: SubmitInvalidResponse, Message: strings.Join(validationErrors, "; ")}
	}
	// answers on a page the branch skipped are never stored: they saw no checks
	PruneUnreachableResponses(form.FormBody, input.Responses)

	// a file answer must point at an asset that exists in this workspace and was really uploaded to S3
	for _, name := range FormFileFieldNames(form.FormBody) {
		raw, ok := input.Responses[name].(string)
		if !ok || raw == "" {
			continue
		}
		assetId, err := uuid.Parse(raw)
		if err != nil {
			return SubmitResult{}, &SubmitError{Code: SubmitUnknownFile}
		}
		if _, err := storage.ValidateForAttach(ctx, queries, assetId, form.WorkspaceID); err != nil {
			return SubmitResult{}, &SubmitError{Code: SubmitUnknownFile}
		}
	}

	answersHash := ResponseAnswersHash(input.Responses)
	responseScope := repository.GetAllFormResponsesParams{FormID: form.ID, WorkspaceID: form.WorkspaceID}

	// a form that allows edits updates the responder's earlier answer instead of piling up a second response
	if form.AllowResponseUpdate && input.UserID != uuid.Nil {
		existing, err := repository.FindLatestUserFormResponse(ctx, queries, responseScope, input.UserID)
		if err == nil {
			var updatedEmail *string
			if form.OneResponsePerEmail {
				email := FindResponseEmail(form.FormBody, input.Responses)
				if email == "" {
					return SubmitResult{}, &SubmitError{Code: SubmitEmailRequired}
				}
				updatedEmail = &email
			}
			updated, err := repository.UpdateFormResponseAnswers(ctx, queries, repository.FormResponseRefParams{
				ResponseID: existing.ID, FormID: form.ID, WorkspaceID: form.WorkspaceID,
			}, input.Responses, answersHash, updatedEmail)
			if err != nil {
				if dbx.IsUniqueViolation(err) {
					return SubmitResult{}, &SubmitError{Code: SubmitAlreadyAnswered}
				}
				return SubmitResult{}, err
			}
			if !updated {
				return SubmitResult{}, &SubmitError{Code: SubmitResponseMissing}
			}
			if assetIds := ResponseAssetIDs(form.FormBody, input.Responses); len(assetIds) > 0 {
				if err := storage.AttachMany(ctx, queries, assetIds, form.WorkspaceID); err != nil {
					go jobs.LogError(CreateFormResponseCode, input.UserEmail, form.WorkspaceID, repository.FormResponsesObjectType,
						repository.LogData{"error": "could not attach files to the edited response: " + err.Error()})
				}
			}
			ClearDraft(ctx, queries, form, input.DraftKey)
			go workflow.Dispatch(context.Background(), form.WorkspaceID, workflow.TriggerFormResponse, model.WorkflowTriggerConfig{
				"event":        "updated",
				"form_id":      form.ID.String(),
				"form_title":   form.Title,
				"response_id":  existing.ID.String(),
				"response":     input.Responses,
				"workspace_id": form.WorkspaceID.String(),
			}, "form_response_updated:"+existing.ID.String()+":"+answersHash)
			return SubmitResult{ResponseID: existing.ID, Updated: true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return SubmitResult{}, err
		}
	}

	// cap only new responses: an edit adds none; shortcut: the check races two submissions by one, revisit with an atomic counter.
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(ctx, queries, repository.GetFormResponsesCountParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			return SubmitResult{}, err
		}
		if existingResponses >= int64(form.MaxResponses) {
			return SubmitResult{}, &SubmitError{Code: SubmitNoResponsesLeft}
		}
	}

	// flag an answer set that was already submitted, but keep the response
	var duplicateOf *string
	if existing, err := repository.FindFormResponseByAnswersHash(ctx, queries, responseScope, answersHash); err == nil {
		duplicate := existing.ID.String()
		duplicateOf = &duplicate
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return SubmitResult{}, err
	}

	// keep the count check for historical responses; the unique Postgres index closes the race
	var singleResponseUserID *string
	if (form.AllowMultipleResponses == nil || !*form.AllowMultipleResponses) && input.UserID != uuid.Nil {
		existingResponses, err := repository.GetUserFormResponsesCount(ctx, queries, responseScope, input.UserID)
		if err != nil {
			return SubmitResult{}, err
		}
		if existingResponses > 0 {
			return SubmitResult{}, &SubmitError{Code: SubmitAlreadyAnswered}
		}
		userID := input.UserID.String()
		singleResponseUserID = &userID
	}

	var singleResponseEmail *string
	if form.OneResponsePerEmail {
		email := FindResponseEmail(form.FormBody, input.Responses)
		if email == "" {
			return SubmitResult{}, &SubmitError{Code: SubmitEmailRequired}
		}
		singleResponseEmail = &email
	}

	responseID, err := shared.GenerateUuidV7()
	if err != nil {
		return SubmitResult{}, err
	}
	savedResponse, err := repository.CreateFormResponse(ctx, queries, repository.CreateFormResponseParams{
		ID:                   responseID,
		FormID:               form.ID,
		WorkspaceID:          form.WorkspaceID,
		CreatedByID:          input.UserID,
		DeviceIp:             &input.DeviceIP,
		SingleResponseUserID: singleResponseUserID,
		SingleResponseEmail:  singleResponseEmail,
		AnswersHash:          answersHash,
		DuplicateOf:          duplicateOf,
		Response:             input.Responses,
	})
	if err != nil {
		if dbx.IsUniqueViolation(err) {
			return SubmitResult{}, &SubmitError{Code: SubmitAlreadyAnswered}
		}
		return SubmitResult{}, &SubmitError{Code: SubmitSaveFailed}
	}

	ClearDraft(ctx, queries, form, input.DraftKey)

	// pin the uploaded assets to the stored response: they now live and die with it
	if assetIds := ResponseAssetIDs(form.FormBody, input.Responses); len(assetIds) > 0 {
		if err := storage.AttachMany(ctx, queries, assetIds, form.WorkspaceID); err != nil {
			go jobs.LogError(CreateFormResponseCode, input.UserEmail, form.WorkspaceID, repository.FormResponsesObjectType,
				repository.LogData{"error": "could not attach files to the response: " + err.Error(), "form_id": form.ID.String()})
		}
	}

	// the form can be deleted mid-save: re-check it and remove the response if gone; the idempotent purge finishes cleanup
	recheck := input.Recheck
	if recheck == nil {
		recheck = defaultRecheck
	}
	if err := recheck(ctx, queries, form); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if cleanupErr := repository.DeleteFormResponsesByFormId(ctx, queries, responseScope); cleanupErr != nil {
				go jobs.LogError(CreateFormResponseCode, input.UserEmail, form.WorkspaceID, repository.FormResponsesObjectType,
					repository.LogData{"error": "cleanup of response for a deleted form failed: " + cleanupErr.Error(), "form_id": form.ID.String()})
			}
			return SubmitResult{}, &SubmitError{Code: SubmitFormNotFound}
		}
		// the response is already saved: a failed re-check must not turn it into an error the user retries into a duplicate
		go jobs.LogError(CreateFormResponseCode, input.UserEmail, form.WorkspaceID, repository.FormResponsesObjectType,
			repository.LogData{"error": "could not re-check form after saving response: " + err.Error(), "form_id": form.ID.String()})
	}

	AfterResponseCreated(ctx, queries, form, savedResponse.ID, input.Responses, input.UserID)
	return SubmitResult{ResponseID: savedResponse.ID}, nil
}
