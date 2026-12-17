package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"
	"bizMate/shared"
	"bizMate/storage"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func createNewForm(w http.ResponseWriter, r *http.Request) error {
	userEmail := authn.UserEmailFromContext(r.Context())
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateFormWithBodyReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(create_form, userEmail, workspaceId, repository.FormObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	title, validTitle := normalizeFormTitle(reqBody.Title)
	if !validTitle {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Title")+i18n.ToLocalStringCtx(r.Context(), "is required"))
	}
	reqBody.Title = title

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	if validationErrors := repository.ValidateFormBodyMeta(i18n.LangFromContext(r.Context()), reqBody.FormBody); len(validationErrors) > 0 {
		jsonStr, err := json.Marshal(validationErrors)
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		return httpx.NewError(http.StatusBadRequest, string(jsonStr))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if err = queries.CreateForm(r.Context(), repository.CreateFormParams{
		ID:                      id,
		WorkspaceID:             workspaceId,
		CreatedByID:             userId,
		Title:                   reqBody.Title,
		Description:             reqBody.Description,
		Active:                  reqBody.Active,
		SendResponseEmail:       reqBody.SendResponseEmail,
		AllowAnonymousResponses: reqBody.AllowAnonymousResponses,
		AllowMultipleResponses:  reqBody.AllowMultipleResponses,
		SubmitText:              &reqBody.SubmitText,
		CancelText:              &reqBody.CancelText,
		FormBody:                reqBody.FormBody,
		LogoUrl:                 reqBody.LogoUrl,
		PrimaryColor:            reqBody.PrimaryColor,
		ThankYouMessage:         reqBody.ThankYouMessage,
		RedirectUrl:             reqBody.RedirectUrl,
		MaxResponses:            reqBody.MaxResponses,
		ClosesAt:                closesAt,
		OneResponsePerEmail:     reqBody.OneResponsePerEmail,
		AllowResponseUpdate:     reqBody.AllowResponseUpdate,
	}); err != nil {
		go jobs.LogErrorFor(create_form, userEmail, workspaceId, repository.FormObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(
		create_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"id": id.String(), "title": reqBody.Title},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
		id,
		i18n.ToLocalStringCtx(r.Context(), "Form created successfully, you can now add fields to the form"),
	))
	return nil
}

func paginateForms(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	paginationRes := httpx.PaginationResponse[contracts.FormSummary]{}
	paginationRes.ParseQueryHTTP(r, 50)

	var search *string
	if value := strings.TrimSpace(r.URL.Query().Get("search")); value != "" {
		search = &value
	}
	var active *bool
	if value := r.URL.Query().Get("active"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
		}
		active = &parsed
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	forms, err := queries.PaginateForms(r.Context(), repository.PaginateFormsParams{
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.Page - 1) * paginationRes.Limit,
		Search:      search,
		Active:      active,
	})

	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.FormSummariesFromRows(forms)
	formsCount, err := queries.GetFormsCount(r.Context(), repository.GetFormsCountParams{
		WorkspaceID: workspaceId,
		Search:      search,
		Active:      active,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formsCount
	paginationRes.BuildPaginationResponse()
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Forms fetched successfully")))
	return nil
}

func getOneForm(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	if _formId == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	formId, err := shared.StringToUuid(_formId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	// this route is reachable logged-out: the workspace comes from the URL, not the token
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	// inactive forms are members-only; anonymous or cross-workspace visitors get a 404
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	member := false
	if userId != uuid.Nil {
		member, err = queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
			UserID:      userId,
			WorkspaceID: workspaceId,
		})
		if err != nil {
			member = false
		}
	}
	if form.Active == nil || !*form.Active {
		if !member {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
	}
	// notification routing names workspace members: respondents must not see it
	if !member {
		form.NotificationRules = nil
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.FormFromModel(form), i18n.ToLocalStringCtx(r.Context(), "Form received successfully")))
	return nil
}

func updateFormById(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.UpdateFormReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(update_form, userEmail, workspaceId, repository.FormObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	title, validTitle := normalizeFormTitle(reqBody.Title)
	if !validTitle {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Title")+i18n.ToLocalStringCtx(r.Context(), "is required"))
	}
	reqBody.Title = title

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil || form.ID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Form not found"))
	}
	rules := reqBody.NotificationRules
	if rules == nil {
		// an older client may omit the rules: keep what the form already has
		rules = form.NotificationRules
	}
	if validationErrors := repository.ValidateNotificationRules(i18n.LangFromContext(r.Context()), rules, form.FormBody); len(validationErrors) > 0 {
		jsonStr, _ := json.Marshal(validationErrors)
		return httpx.NewError(http.StatusBadRequest, string(jsonStr))
	}
	if err = queries.UpdateForm(r.Context(), repository.UpdateFormParams{
		ID:                      reqBody.ID,
		WorkspaceID:             workspaceId,
		Title:                   reqBody.Title,
		Description:             reqBody.Description,
		Active:                  reqBody.Active,
		SendResponseEmail:       reqBody.SendResponseEmail,
		AllowAnonymousResponses: reqBody.AllowAnonymousResponses,
		AllowMultipleResponses:  reqBody.AllowMultipleResponses,
		SubmitText:              &reqBody.SubmitText,
		CancelText:              &reqBody.CancelText,
		LogoUrl:                 reqBody.LogoUrl,
		PrimaryColor:            reqBody.PrimaryColor,
		ThankYouMessage:         reqBody.ThankYouMessage,
		RedirectUrl:             reqBody.RedirectUrl,
		MaxResponses:            reqBody.MaxResponses,
		ClosesAt:                closesAt,
		OneResponsePerEmail:     reqBody.OneResponsePerEmail,
		AllowResponseUpdate:     reqBody.AllowResponseUpdate,
		NotificationRules:       rules,
	}); err != nil {
		go jobs.LogErrorFor(update_form, userEmail, workspaceId, repository.FormObjectType, err)
		return httpx.NewError(http.StatusBadRequest)
	}

	go jobs.LogInfo(
		update_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"id": reqBody.ID.String()},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(reqBody.ID, i18n.ToLocalStringCtx(r.Context(), "Form updated successfully")))
	return nil
}

// purgeFormResponsesByFormId is a var so tests can simulate a failing purge.
var purgeFormResponsesByFormId = repository.DeleteFormResponsesByFormId

func deleteFormById(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_formId := r.PathValue("formId")
	if _formId == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	formId, err := shared.StringToUuid(_formId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// Read the body before the soft delete: afterwards the form is gone and the purged responses are the only link to their assets.
	form, _ := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	// Mark the form deleted first: GetFormById filters deleted rows, stopping new submissions before the purge.
	if err = queries.DeleteForm(r.Context(), repository.DeleteFormParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	}); err != nil {
		go jobs.LogErrorFor(delete_form, userEmail, workspaceId, repository.FormObjectType, err, repository.LogData{"formId": formId.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	// Purge after the soft delete; a late submission re-checks the form and removes itself, and both steps are idempotent.

	// collect the assets the responses reference before the purge removes them
	assetIds := map[uuid.UUID]bool{}
	if err := repository.ForEachFormResponse(r.Context(), queries, repository.GetAllFormResponsesParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	}, func(response repository.FormResponseView) error {
		for _, id := range responseAssetIds(form.FormBody, response.Response) {
			assetIds[id] = true
		}
		return nil
	}); err != nil {
		go jobs.LogError(delete_form, userEmail, workspaceId, repository.FormObjectType, repository.LogData{"error": "collecting assets of responses failed: " + err.Error(), "formId": formId.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := purgeFormResponsesByFormId(r.Context(), queries, repository.GetAllFormResponsesParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	}); err != nil {
		go jobs.LogError(delete_form, userEmail, workspaceId, repository.FormObjectType, repository.LogData{"error": "cascade delete of responses failed: " + err.Error(), "formId": formId.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	// assets are generic uploads: delete the ones the purged responses referenced, row and S3 object together
	for id := range assetIds {
		asset, err := queries.GetAsset(r.Context(), repository.GetAssetParams{ID: id, WorkspaceID: workspaceId})
		if err != nil {
			continue
		}
		if err := storage.Delete(r.Context(), queries, asset); err != nil {
			go jobs.LogError(delete_form, userEmail, workspaceId, repository.FormObjectType, repository.LogData{"error": "cascade delete of asset failed: " + err.Error(), "formId": formId.String(), "assetId": id.String()})
		}
	}

	// Mongo cleanup is best-effort: the form is already deleted in Postgres, so a failure here must not report an error.
	if mongoDb, err := dbx.GetMongoDB(); err == nil {
		if err := repository.DeleteFormDraftsByFormId(r.Context(), mongoDb, repository.GetAllFormResponsesParams{
			FormID:      formId,
			WorkspaceID: workspaceId,
		}); err != nil {
			go jobs.LogError(delete_form, userEmail, workspaceId, repository.FormObjectType, repository.LogData{"error": "cascade delete of drafts failed: " + err.Error(), "formId": formId.String()})
		}
		if err := repository.DeleteFormViewsByFormId(r.Context(), mongoDb, formId); err != nil {
			go jobs.LogError(delete_form, userEmail, workspaceId, repository.FormObjectType, repository.LogData{"error": "cascade delete of views failed: " + err.Error(), "formId": formId.String()})
		}
	}

	go jobs.LogInfo(delete_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"formId": formId.String()},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(formId, i18n.ToLocalStringCtx(r.Context(), "Form deleted successfully")))
	return nil
}
