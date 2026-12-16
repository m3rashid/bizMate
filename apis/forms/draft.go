package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/mongo"
)

// maxDraftSize caps one saved draft: a partial answer set is small, and the
// endpoint is anonymous.
const maxDraftSize = 100 * 1024

// draftKey identifies whose draft this is: a member's account, or the random
// token an anonymous responder keeps in their browser.
func draftKey(r *http.Request, token string) string {
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId != uuid.Nil {
		return "user:" + userId.String()
	}
	if len(token) >= 8 && len(token) <= 100 {
		return "token:" + token
	}
	return ""
}

// formFromUrl resolves the workspace from the URL and the form id from the
// path, the same tenant scoping the public submit route uses.
func formFromUrl(r *http.Request) (repository.Form, error) {
	formId, err := utils.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return repository.Form{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return repository.Form{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Form{}, utils.NewError(http.StatusInternalServerError)
	}
	form, err := repository.New(pgConn).GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Form{}, utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return repository.Form{}, utils.NewError(http.StatusInternalServerError)
	}
	return form, nil
}

func saveFormDraft(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}

	reqBody := contracts.SaveDraftReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	key := draftKey(r, reqBody.Token)
	if key == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid draft token"))
	}
	if reqBody.Response == nil {
		reqBody.Response = map[string]interface{}{}
	}
	encoded, err := json.Marshal(reqBody.Response)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid draft"))
	}
	if len(encoded) > maxDraftSize {
		return utils.NewError(http.StatusRequestEntityTooLarge, i18n.ToLocalStringCtx(r.Context(), "Draft is too large"))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.UpsertFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	}, reqBody.Response); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// keep files the draft still needs past the short unattached window
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if assetIds := responseAssetIds(form.FormBody, reqBody.Response); len(assetIds) > 0 {
		if err := utils.ExtendForDraft(r.Context(), repository.New(pgConn), assetIds, form.WorkspaceID); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft saved successfully")))
	return nil
}

func getFormDraft(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}
	key := draftKey(r, r.URL.Query().Get("token"))
	if key == "" {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft fetched successfully")))
		return nil
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	draft, err := repository.GetFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	})
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft fetched successfully")))
			return nil
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(draft.Response, i18n.ToLocalStringCtx(r.Context(), "Draft fetched successfully")))
	return nil
}

func deleteFormDraft(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}
	key := draftKey(r, r.URL.Query().Get("token"))
	if key == "" {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft deleted successfully")))
		return nil
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.DeleteFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft deleted successfully")))
	return nil
}

// getMyFormResponse returns the signed-in responder's earlier answer: a form
// that allows edits reopens it prefilled, and one that does not uses it to say
// up front that this responder already answered.
func getMyFormResponse(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Response fetched successfully")))
		return nil
	}

	empty := func() error {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Response fetched successfully")))
		return nil
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	response, err := repository.FindLatestUserFormResponse(r.Context(), repository.New(pgConn), repository.GetAllFormResponsesParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID,
	}, userId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return empty()
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	// only the answers: notes, status and assignee are member-only review data
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.MyFormResponse{
		ID:        response.ID,
		Response:  response.Response,
		CreatedAt: response.CreatedAt,
	}, i18n.ToLocalStringCtx(r.Context(), "Response fetched successfully")))
	return nil
}

// clearDraft removes a draft once its answers were submitted; failures are
// harmless because the draft expires.
func clearDraft(r *http.Request, form repository.Form, token string) {
	key := draftKey(r, token)
	if key == "" {
		return
	}
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return
	}
	_ = repository.DeleteFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	})
}
