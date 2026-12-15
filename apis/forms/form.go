package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func createNewForm(ctx *fiber.Ctx) error {
	userEmail := utils.GetUserEmailFromCtx(ctx)
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := contracts.CreateFormWithBodyReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			create_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	title, validTitle := normalizeFormTitle(reqBody.Title)
	if !validTitle {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Title")+i18n.ToLocalString(ctx, "is required"))
	}
	reqBody.Title = title

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	if validationErrors := repository.ValidateFormBodyMeta(i18n.LangFromCtx(ctx), reqBody.FormBody); len(validationErrors) > 0 {
		jsonStr, err := json.Marshal(validationErrors)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return fiber.NewError(fiber.StatusBadRequest, string(jsonStr))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if err = queries.CreateForm(ctx.Context(), repository.CreateFormParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(
		create_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"id": id.String(), "title": reqBody.Title},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(
			id,
			i18n.ToLocalString(ctx, "Form created successfully, you can now add fields to the form"),
		),
	)
}

func paginateForms(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	paginationRes := utils.PaginationResponse[contracts.FormSummary]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	var search *string
	if value := strings.TrimSpace(ctx.Query("search")); value != "" {
		search = &value
	}
	var active *bool
	if value := ctx.Query("active"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
		}
		active = &parsed
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	forms, err := queries.PaginateForms(ctx.Context(), repository.PaginateFormsParams{
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.Page - 1) * paginationRes.Limit,
		Search:      search,
		Active:      active,
	})

	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.FormSummariesFromRows(forms)
	formsCount, err := queries.GetFormsCount(ctx.Context(), repository.GetFormsCountParams{
		WorkspaceID: workspaceId,
		Search:      search,
		Active:      active,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formsCount
	paginationRes.BuildPaginationResponse()
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Forms fetched successfully")),
	)
}

func getOneForm(ctx *fiber.Ctx) error {
	_formId := ctx.Params("formId")
	if _formId == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown form"))
	}

	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown form"))
	}

	// this route is reachable logged-out: the workspace comes from the URL, not the token
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
	}

	// inactive forms are members-only; anonymous or cross-workspace visitors get a 404
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	member := false
	if userId != uuid.Nil {
		member, err = queries.IsUserWorkspaceMember(ctx.Context(), repository.IsUserWorkspaceMemberParams{
			UserID:      userId,
			WorkspaceID: workspaceId,
		})
		if err != nil {
			member = false
		}
	}
	if form.Active == nil || !*form.Active {
		if !member {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
	}
	// notification routing names workspace members: respondents must not see it
	if !member {
		form.NotificationRules = nil
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.FormFromModel(form), i18n.ToLocalString(ctx, "Form received successfully")),
	)
}

func updateFormById(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := contracts.UpdateFormReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			update_form,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	title, validTitle := normalizeFormTitle(reqBody.Title)
	if !validTitle {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Title")+i18n.ToLocalString(ctx, "is required"))
	}
	reqBody.Title = title

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil || form.ID == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Form not found"))
	}
	rules := reqBody.NotificationRules
	if rules == nil {
		// an older client may omit the rules: keep what the form already has
		rules = form.NotificationRules
	}
	if validationErrors := repository.ValidateNotificationRules(i18n.LangFromCtx(ctx), rules, form.FormBody); len(validationErrors) > 0 {
		jsonStr, _ := json.Marshal(validationErrors)
		return fiber.NewError(fiber.StatusBadRequest, string(jsonStr))
	}
	if err = queries.UpdateForm(ctx.Context(), repository.UpdateFormParams{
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
		return fiber.NewError(fiber.StatusBadRequest)
	}

	go utils.LogInfo(
		update_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"id": reqBody.ID.String()},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(reqBody.ID, i18n.ToLocalString(ctx, "Form updated successfully")),
	)
}

// purgeFormResponsesByFormId is a var so tests can simulate a failing purge.
var purgeFormResponsesByFormId = repository.DeleteFormResponsesByFormId

func deleteFormById(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	_formId := ctx.Params("formId")
	if _formId == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown form"))
	}

	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// Read the body before the soft delete: after it the form is gone, and the
	// responses about to be purged are the only remaining link to their assets.
	form, _ := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	// Mark the form deleted first: GetFormById filters deleted rows, so this
	// stops new submissions before the responses are purged.
	if err = queries.DeleteForm(ctx.Context(), repository.DeleteFormParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// Purge the responses only after the soft delete. A submission that
	// read the form before the delete can still insert after this purge;
	// submitFormResponse re-checks the form after inserting and removes its
	// response if the form is gone. Both steps are idempotent: if the purge
	// fails the request reports it, and retrying the same delete repeats the
	// soft delete (a no-op) and the purge, finishing the cleanup.

	// collect the assets the responses reference before the purge removes them
	assetIds := map[uuid.UUID]bool{}
	if err := repository.ForEachFormResponse(ctx.Context(), queries, repository.GetAllFormResponsesParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := purgeFormResponsesByFormId(ctx.Context(), queries, repository.GetAllFormResponsesParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// assets are generic uploads: delete the ones the purged responses
	// referenced, row and S3 object together
	for id := range assetIds {
		asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{ID: id, WorkspaceID: workspaceId})
		if err != nil {
			continue
		}
		if err := utils.Delete(ctx.Context(), queries, asset); err != nil {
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.DeleteFormDraftsByFormId(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(delete_form,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"formId": formId.String()},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(formId, i18n.ToLocalString(ctx, "Form deleted successfully")),
	)
}
