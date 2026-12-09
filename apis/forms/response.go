package forms

import (
	"bizMate/apis/notifications"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/mongo"
)

func submitFormResponse(ctx *fiber.Ctx) error {
	formId := ctx.Params("formId")
	formUid, err := utils.StringToUuid(formId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	// submissions are public: the workspace comes from the URL, not the token
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := formResponseReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil || formId == "" {
		go utils.LogError(
			create_form_response,
			userEmail,
			uuid.Nil,
			repository.FormResponsesObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	deviceIp := utils.GetDeviceIP(ctx)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{
		ID:          formUid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		go utils.LogError(
			create_form_response,
			userEmail,
			uuid.Nil,
			repository.FormResponsesObjectType,
			repository.LogData{"error": err.Error()},
		)
		return ctx.SendStatus(fiber.StatusInternalServerError)
	}

	if form.ID == uuid.Nil {
		return ctx.SendStatus(fiber.StatusInternalServerError)
	}

	if !*form.Active {
		return fiber.NewError(fiber.StatusTooEarly, i18n.ToLocalString(ctx, "Form is not active"))
	}

	if !*form.AllowAnonymousResponses && userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if validationErrors := validateFormResponses(i18n.LangFromCtx(ctx), form.FormBody, reqBody.Responses); len(validationErrors) > 0 {
		return fiber.NewError(fiber.StatusBadRequest, strings.Join(validationErrors, "; "))
	}

	// Keep the count check for historical responses; the unique MongoDB key closes the race.
	var singleResponseUserID *string
	if !*form.AllowMultipleResponses && userId != uuid.Nil {
		existingResponses, err := repository.GetUserFormResponsesCount(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		}, userId)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if existingResponses > 0 {
			return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "You have already responded to this form"))
		}
		userID := userId.String()
		singleResponseUserID = &userID
	}

	formResponse := repository.CreateFormResponseParams{
		FormID:               form.ID,
		WorkspaceID:          form.WorkspaceID,
		CreatedByID:          userId,
		DeviceIp:             &deviceIp,
		SingleResponseUserID: singleResponseUserID,
		Response:             reqBody.Responses,
	}

	createResponseRes, err := repository.CreateFormResponse(ctx.Context(), mongoDb, formResponse)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "You have already responded to this form"))
		}
		go utils.LogError(
			create_form_response,
			userEmail,
			form.WorkspaceID,
			repository.FormResponsesObjectType,
			repository.LogData{"error": err.Error(), "form_id": form.ID.String()},
		)
		return fiber.NewError(fiber.StatusInternalServerError, i18n.ToLocalString(ctx, "Could not save response"))
	}

	// The form can be deleted while this response is being saved: deleteFormById
	// hides the form before purging responses, so the purge can miss an insert
	// that lands after it. Re-check the form and remove the response if it is
	// gone; when it is gone every remaining response of that form is condemned,
	// so re-running the idempotent purge is the cleanup.
	if _, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{
		ID:          form.ID,
		WorkspaceID: form.WorkspaceID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if cleanupErr := repository.DeleteFormResponsesByFormId(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
				FormID:      form.ID,
				WorkspaceID: form.WorkspaceID,
			}); cleanupErr != nil {
				go utils.LogError(
					create_form_response,
					userEmail,
					form.WorkspaceID,
					repository.FormResponsesObjectType,
					repository.LogData{"error": "cleanup of response for a deleted form failed: " + cleanupErr.Error(), "form_id": form.ID.String()},
				)
			}
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		// The response is already saved: a failed re-check must not turn a
		// successful save into an error the user retries into a duplicate.
		go utils.LogError(
			create_form_response,
			userEmail,
			form.WorkspaceID,
			repository.FormResponsesObjectType,
			repository.LogData{"error": "could not re-check form after saving response: " + err.Error(), "form_id": form.ID.String()},
		)
	}

	// live analytics: a fresh response must not be served from the cached analysis
	go invalidateFormAnalyticsCache(form.ID)

	// notify the owner in-app and queue the digest email; never blocks the save
	notifications.NotifyFormResponse(ctx.Context(), queries, form, fmt.Sprint(createResponseRes.InsertedID))

	go utils.LogInfo(
		create_form_response,
		userEmail,
		form.WorkspaceID,
		repository.FormResponsesObjectType,
		repository.LogData{"formId": form.ID.String(), "response_id": createResponseRes.InsertedID},
	)
	return ctx.Status(fiber.StatusCreated).JSON(
		utils.SendResponse(createResponseRes.InsertedID, i18n.ToLocalString(ctx, "Response submitted successfully")),
	)
}

func getFormResponseCount(ctx *fiber.Ctx) error {
	_formId := ctx.Params("formId")
	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	formResponsesCount, err := repository.GetFormResponsesCount(ctx.Context(), mongoDb, repository.GetFormResponsesCountParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(formResponsesCount, i18n.ToLocalString(ctx, "Response count fetched successfully")),
	)
}

func getFormResponseAnalysis(ctx *fiber.Ctx) error {
	_formId := ctx.Params("formId")
	if _formId == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid form id"))
	}

	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil || userId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unauthorized"))
	}

	formId, err := utils.StringToUuid(_formId)
	if err != nil || formId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid form id"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	query := repository.New(pgConn)
	form, err := query.GetFormById(ctx.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if formAnalysisResponse, ok := getFormAnalyticsFromCache(formId); ok {
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(formAnalysisResponse, i18n.ToLocalString(ctx, "Form analysis fetched successfully")),
		)
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	formAnalysis := newFormAnalysis(&form)
	err = repository.ForEachFormResponse(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
		FormID:      formId,
		WorkspaceID: form.WorkspaceID,
	}, func(response repository.FormResponse) error {
		addFormResponseToAnalysis(formAnalysis, response)
		return nil
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	response := FormAnalysisResponse{
		Title:       form.Title,
		Description: form.Description,
		Analysis:    formAnalysis,
	}
	go addFormAnalyticsToCache(formId, response)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(response, i18n.ToLocalString(ctx, "Form analysis fetched successfully")),
	)
}

func paginateFormResponses(ctx *fiber.Ctx) error {
	_formId := ctx.Params("formId")
	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	paginationRes := utils.PaginationResponse[repository.FormResponse]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	formResponses, err := repository.PaginateFormResponses(ctx.Context(), mongoConn, repository.PaginateFormResponsesParams{
		WorkspaceID: workspaceId,
		FormID:      formId,
		Limit:       int64(paginationRes.Limit),
		Offset:      int64((paginationRes.CurrentPage - 1) * paginationRes.Limit),
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	paginationRes.Docs = formResponses

	formResponsesCount, err := repository.GetFormResponsesCount(ctx.Context(), mongoConn, repository.GetFormResponsesCountParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formResponsesCount
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Form responses fetched successfully")),
	)
}
