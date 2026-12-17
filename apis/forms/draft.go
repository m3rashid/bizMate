package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"
	"bizMate/storage"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/mongo"
)

// maxDraftSize caps one draft: partial answer sets are small, and the endpoint is anonymous.
const maxDraftSize = 100 * 1024

// draftKey identifies the draft owner: a member's account, or an anonymous responder's browser token.
func draftKey(r *http.Request, token string) string {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId != uuid.Nil {
		return "user:" + userId.String()
	}
	if len(token) >= 8 && len(token) <= 100 {
		return "token:" + token
	}
	return ""
}

// formFromUrl resolves workspace from URL and form id from path, matching the public submit route's tenant scoping.
func formFromUrl(r *http.Request) (repository.Form, error) {
	formId, err := shared.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return repository.Form{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return repository.Form{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.Form{}, httpx.NewError(http.StatusInternalServerError)
	}
	form, err := repository.New(pgConn).GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Form{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return repository.Form{}, httpx.NewError(http.StatusInternalServerError)
	}
	return form, nil
}

func saveFormDraft(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}

	reqBody := contracts.SaveDraftReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	key := draftKey(r, reqBody.Token)
	if key == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid draft token"))
	}
	if reqBody.Response == nil {
		reqBody.Response = map[string]interface{}{}
	}
	encoded, err := json.Marshal(reqBody.Response)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid draft"))
	}
	if len(encoded) > maxDraftSize {
		return httpx.NewError(http.StatusRequestEntityTooLarge, i18n.ToLocalStringCtx(r.Context(), "Draft is too large"))
	}

	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := repository.UpsertFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	}, reqBody.Response); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// keep files the draft still needs past the short unattached window
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if assetIds := responseAssetIds(form.FormBody, reqBody.Response); len(assetIds) > 0 {
		if err := storage.ExtendForDraft(r.Context(), repository.New(pgConn), assetIds, form.WorkspaceID); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft saved successfully")))
	return nil
}

func getFormDraft(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}
	key := draftKey(r, r.URL.Query().Get("token"))
	if key == "" {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft fetched successfully")))
		return nil
	}

	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	draft, err := repository.GetFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	})
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft fetched successfully")))
			return nil
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(draft.Response, i18n.ToLocalStringCtx(r.Context(), "Draft fetched successfully")))
	return nil
}

func deleteFormDraft(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}
	key := draftKey(r, r.URL.Query().Get("token"))
	if key == "" {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft deleted successfully")))
		return nil
	}

	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := repository.DeleteFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Draft deleted successfully")))
	return nil
}

// getMyFormResponse returns the responder's earlier answer: editable forms reopen prefilled, others say so.
func getMyFormResponse(w http.ResponseWriter, r *http.Request) error {
	form, err := formFromUrl(r)
	if err != nil {
		return err
	}
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Response fetched successfully")))
		return nil
	}

	empty := func() error {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Response fetched successfully")))
		return nil
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	response, err := repository.FindLatestUserFormResponse(r.Context(), repository.New(pgConn), repository.GetAllFormResponsesParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID,
	}, userId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return empty()
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	// only the answers: notes, status and assignee are member-only review data
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.MyFormResponse{
		ID:        response.ID,
		Response:  response.Response,
		CreatedAt: response.CreatedAt,
	}, i18n.ToLocalStringCtx(r.Context(), "Response fetched successfully")))
	return nil
}

// clearDraft removes a draft after submission; failures are harmless because drafts expire.
func clearDraft(r *http.Request, form repository.Form, token string) {
	key := draftKey(r, token)
	if key == "" {
		return
	}
	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return
	}
	_ = repository.DeleteFormDraft(r.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	})
}
