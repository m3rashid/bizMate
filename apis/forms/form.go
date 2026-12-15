package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func createNewForm(w http.ResponseWriter, r *http.Request) error {
	userEmail := utils.UserEmailFromContext(r.Context())
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateFormWithBodyReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			create_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	title, validTitle := normalizeFormTitle(reqBody.Title)
	if !validTitle {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Title")+i18n.ToLocalStringCtx(r.Context(), "is required"))
	}
	reqBody.Title = title

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	if validationErrors := repository.ValidateFormBodyMeta(i18n.LangFromContext(r.Context()), reqBody.FormBody); len(validationErrors) > 0 {
		jsonStr, err := json.Marshal(validationErrors)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		return utils.NewError(http.StatusBadRequest, string(jsonStr))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
		go utils.LogError(
			create_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(
		create_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"id": id.String(), "title": reqBody.Title},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(
		id,
		i18n.ToLocalStringCtx(r.Context(), "Form created successfully, you can now add fields to the form"),
	))
	return nil
}

func paginateForms(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	paginationRes := utils.PaginationResponse[contracts.FormSummary]{}
	if err := paginationRes.ParseQueryHTTP(r, 50); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
	}

	var search *string
	if value := strings.TrimSpace(r.URL.Query().Get("search")); value != "" {
		search = &value
	}
	var active *bool
	if value := r.URL.Query().Get("active"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
		}
		active = &parsed
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.FormSummariesFromRows(forms)
	formsCount, err := queries.GetFormsCount(r.Context(), repository.GetFormsCountParams{
		WorkspaceID: workspaceId,
		Search:      search,
		Active:      active,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formsCount
	paginationRes.BuildPaginationResponse()
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Forms fetched successfully")))
	return nil
}

func getOneForm(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	if _formId == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	// this route is reachable logged-out: the workspace comes from the URL, not the token
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	// inactive forms are members-only; anonymous or cross-workspace visitors get a 404
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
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
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
	}
	// notification routing names workspace members: respondents must not see it
	if !member {
		form.NotificationRules = nil
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.FormFromModel(form), i18n.ToLocalStringCtx(r.Context(), "Form received successfully")))
	return nil
}

func updateFormById(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.UpdateFormReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			update_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	title, validTitle := normalizeFormTitle(reqBody.Title)
	if !validTitle {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Title")+i18n.ToLocalStringCtx(r.Context(), "is required"))
	}
	reqBody.Title = title

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil || form.ID == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Form not found"))
	}
	rules := reqBody.NotificationRules
	if rules == nil {
		// an older client may omit the rules: keep what the form already has
		rules = form.NotificationRules
	}
	if validationErrors := repository.ValidateNotificationRules(i18n.LangFromContext(r.Context()), rules, form.FormBody); len(validationErrors) > 0 {
		jsonStr, _ := json.Marshal(validationErrors)
		return utils.NewError(http.StatusBadRequest, string(jsonStr))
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
		go utils.LogError(
			update_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest)
	}

	go utils.LogInfo(
		update_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"id": reqBody.ID.String()},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(reqBody.ID, i18n.ToLocalStringCtx(r.Context(), "Form updated successfully")))
	return nil
}

// purgeFormResponsesByFormId is a var so tests can simulate a failing purge.
var purgeFormResponsesByFormId = repository.DeleteFormResponsesByFormId

func deleteFormById(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_formId := r.PathValue("formId")
	if _formId == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// Read the body before the soft delete: after it the form is gone, and the
	// responses about to be purged are the only remaining link to their assets.
	form, _ := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	// Mark the form deleted first: GetFormById filters deleted rows, so this
	// stops new submissions before the responses are purged.
	if err = queries.DeleteForm(r.Context(), repository.DeleteFormParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	}); err != nil {
		go utils.LogError(
			delete_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error(), "formId": formId.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	// Purge the responses only after the soft delete. A submission that
	// read the form before the delete can still insert after this purge;
	// submitFormResponse re-checks the form after inserting and removes its
	// response if the form is gone. Both steps are idempotent: if the purge
	// fails the request reports it, and retrying the same delete repeats the
	// soft delete (a no-op) and the purge, finishing the cleanup.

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
		go utils.LogError(
			delete_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": "collecting assets of responses failed: " + err.Error(), "formId": formId.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	if err := purgeFormResponsesByFormId(r.Context(), queries, repository.GetAllFormResponsesParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	}); err != nil {
		go utils.LogError(
			delete_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": "cascade delete of responses failed: " + err.Error(), "formId": formId.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	// assets are generic uploads: delete the ones the purged responses
	// referenced, row and S3 object together
	for id := range assetIds {
		asset, err := queries.GetAsset(r.Context(), repository.GetAssetParams{ID: id, WorkspaceID: workspaceId})
		if err != nil {
			continue
		}
		if err := utils.Delete(r.Context(), queries, asset); err != nil {
			go utils.LogError(
				delete_form,
				userEmail,
				workspaceId,
				repository.FormObjectType,
				repository.LogData{"error": "cascade delete of asset failed: " + err.Error(), "formId": formId.String(), "assetId": id.String()},
			)
		}
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.DeleteFormDraftsByFormId(r.Context(), mongoDb, repository.GetAllFormResponsesParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	}); err != nil {
		go utils.LogError(
			delete_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": "cascade delete of drafts failed: " + err.Error(), "formId": formId.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(delete_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"formId": formId.String()},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(formId, i18n.ToLocalStringCtx(r.Context(), "Form deleted successfully")))
	return nil
}
