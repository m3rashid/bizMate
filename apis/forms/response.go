package forms

import (
	"bizMate/apis/notifications"
	"bizMate/assets"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// getFormForResponseRecheck is a var so tests can simulate a database error
// exactly at the post-save re-check.
var getFormForResponseRecheck = func(ctx context.Context, queries *repository.Queries, form repository.Form) error {
	_, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: form.ID, WorkspaceID: form.WorkspaceID})
	return err
}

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

	// a hidden field real people never see: only bots fill it
	if reqBody.Honeypot != "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid submission"))
	}
	delete(reqBody.Responses, "_hp")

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

	if form.ClosesAt.Valid && time.Now().After(form.ClosesAt.Time) {
		return fiber.NewError(fiber.StatusGone, i18n.ToLocalString(ctx, "This form is closed"))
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

	// answers on a page the branch skipped are never stored: they saw no checks
	pruneUnreachableResponses(form.FormBody, reqBody.Responses)

	// a file answer must point at an asset that exists in this workspace and
	// was really uploaded to S3
	for _, name := range formFileFieldNames(form.FormBody) {
		raw, ok := reqBody.Responses[name].(string)
		if !ok || raw == "" {
			continue
		}
		assetId, err := uuid.Parse(raw)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown file"))
		}
		if _, err := assets.ValidateForAttach(ctx.Context(), queries, assetId, form.WorkspaceID); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown file"))
		}
	}

	answersHash := responseAnswersHash(reqBody.Responses)
	responseScope := repository.GetAllFormResponsesParams{FormID: form.ID, WorkspaceID: form.WorkspaceID}

	// a form that allows edits updates the responder's earlier answer instead
	// of piling up a second response
	if form.AllowResponseUpdate && userId != uuid.Nil {
		existing, err := repository.FindLatestUserFormResponse(ctx.Context(), mongoDb, responseScope, userId)
		if err == nil {
			var updatedEmail *string
			if form.OneResponsePerEmail {
				email := findResponseEmail(form.FormBody, reqBody.Responses)
				if email == "" {
					return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "An email answer is required for this form"))
				}
				updatedEmail = &email
			}
			updated, err := repository.UpdateFormResponseAnswers(ctx.Context(), mongoDb, repository.FormResponseRefParams{
				ResponseID: existing.ID, FormID: form.ID, WorkspaceID: form.WorkspaceID,
			}, reqBody.Responses, answersHash, updatedEmail)
			if err != nil {
				if mongo.IsDuplicateKeyError(err) {
					return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "You have already responded to this form"))
				}
				return fiber.NewError(fiber.StatusInternalServerError)
			}
			if !updated {
				return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown response"))
			}
			if assetIds := responseAssetIds(form.FormBody, reqBody.Responses); len(assetIds) > 0 {
				if err := assets.AttachMany(ctx.Context(), queries, assetIds, form.WorkspaceID); err != nil {
					go utils.LogError(create_form_response, userEmail, form.WorkspaceID, repository.FormResponsesObjectType,
						repository.LogData{"error": "could not attach files to the edited response: " + err.Error()})
				}
			}
			clearDraft(ctx, form, reqBody.DraftToken)
			go invalidateFormAnalyticsCache(form.ID)
			go workflow.Dispatch(context.Background(), form.WorkspaceID, workflow.TriggerFormResponse, repository.WorkflowTriggerConfig{
				"event":        "updated",
				"form_id":      form.ID.String(),
				"form_title":   form.Title,
				"response_id":  existing.ID.Hex(),
				"response":     reqBody.Responses,
				"workspace_id": form.WorkspaceID.String(),
			}, "form_response_updated:"+existing.ID.Hex()+":"+answersHash)
			return ctx.Status(fiber.StatusOK).JSON(
				utils.SendResponse(existing.ID.Hex(), i18n.ToLocalString(ctx, "Response updated successfully")),
			)
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	// cap only new responses: an edit adds none
	// shortcut: the cap is checked before insert, so two simultaneous
	// submissions can both pass it by one; revisit with an atomic counter.
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(ctx.Context(), mongoDb, repository.GetFormResponsesCountParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if existingResponses >= int64(form.MaxResponses) {
			return fiber.NewError(fiber.StatusGone, i18n.ToLocalString(ctx, "This form is no longer accepting responses"))
		}
	}

	// flag an answer set that was already submitted, but keep the response
	var duplicateOf *string
	if existing, err := repository.FindFormResponseByAnswersHash(ctx.Context(), mongoDb, responseScope, answersHash); err == nil {
		duplicate := existing.ID.Hex()
		duplicateOf = &duplicate
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return fiber.NewError(fiber.StatusInternalServerError)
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

	var singleResponseEmail *string
	if form.OneResponsePerEmail {
		email := findResponseEmail(form.FormBody, reqBody.Responses)
		if email == "" {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "An email answer is required for this form"))
		}
		singleResponseEmail = &email
	}

	formResponse := repository.CreateFormResponseParams{
		FormID:               form.ID,
		WorkspaceID:          form.WorkspaceID,
		CreatedByID:          userId,
		DeviceIp:             &deviceIp,
		SingleResponseUserID: singleResponseUserID,
		SingleResponseEmail:  singleResponseEmail,
		AnswersHash:          answersHash,
		DuplicateOf:          duplicateOf,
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

	clearDraft(ctx, form, reqBody.DraftToken)

	// pin the uploaded assets to the stored response: they now live and die
	// with it
	if assetIds := responseAssetIds(form.FormBody, reqBody.Responses); len(assetIds) > 0 {
		if err := assets.AttachMany(ctx.Context(), queries, assetIds, form.WorkspaceID); err != nil {
			go utils.LogError(create_form_response, userEmail, form.WorkspaceID, repository.FormResponsesObjectType,
				repository.LogData{"error": "could not attach files to the response: " + err.Error(), "form_id": form.ID.String()})
		}
	}

	// The form can be deleted while this response is being saved: deleteFormById
	// hides the form before purging responses, so the purge can miss an insert
	// that lands after it. Re-check the form and remove the response if it is
	// gone; when it is gone every remaining response of that form is condemned,
	// so re-running the idempotent purge is the cleanup.
	if err := getFormForResponseRecheck(ctx.Context(), queries, form); err != nil {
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
	responseID, _ := createResponseRes.InsertedID.(primitive.ObjectID)
	// notify the owner and every member matched by the form's routing rules;
	// never blocks the save
	extraRecipients := []uuid.UUID{}
	for _, rule := range form.NotificationRules {
		if !workflow.EvaluateConditions(rule.Condition, reqBody.Responses) {
			continue
		}
		for _, rawUserID := range rule.UserIDs {
			if userID, err := uuid.Parse(rawUserID); err == nil {
				extraRecipients = append(extraRecipients, userID)
			}
		}
	}
	notifications.NotifyFormResponse(ctx.Context(), queries, form, responseID.Hex(), extraRecipients)
	go workflow.Dispatch(context.Background(), form.WorkspaceID, workflow.TriggerFormResponse, repository.WorkflowTriggerConfig{
		"event":           "created",
		"form_id":         form.ID.String(),
		"form_title":      form.Title,
		"response_id":     responseID.Hex(),
		"response":        reqBody.Responses,
		"workspace_id":    form.WorkspaceID.String(),
		"submitted_by_id": userId.String(),
	}, "form_response:"+responseID.Hex())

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

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	views, sources, devices, err := repository.GetFormViewStats(ctx.Context(), mongoDb, formId, workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// buckets depend on the viewer's timezone, so they never ride the cache
	responsesByDay, err := repository.GetFormResponsesByDay(
		ctx.Context(),
		mongoDb,
		repository.GetAllFormResponsesParams{FormID: formId, WorkspaceID: form.WorkspaceID},
		ctx.Query("timezone"),
	)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	responsesOverTime := make([]TimeBucket, 0, len(responsesByDay))
	for date, count := range responsesByDay {
		responsesOverTime = append(responsesOverTime, TimeBucket{Date: date, Count: count})
	}
	sort.Slice(responsesOverTime, func(i, j int) bool { return responsesOverTime[i].Date < responsesOverTime[j].Date })

	formAnalysisResponse, cached := getFormAnalyticsFromCache(formId)
	if !cached {
		formAnalysis := newFormAnalysis(&form)
		counters := newAnalysisCounters()
		err = repository.ForEachFormResponse(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
			FormID:      formId,
			WorkspaceID: form.WorkspaceID,
		}, func(response repository.FormResponse) error {
			addFormResponseToAnalysis(formAnalysis, response)
			addShownToAnalysis(formAnalysis, form.FormBody, response.Response)
			counters.add(response, formAnalysis)
			return nil
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		formAnalysisResponse = FormAnalysisResponse{
			Title:       form.Title,
			Description: form.Description,
			Analysis:    formAnalysis,
			Summary:     counters.summary(views, sources, devices, formAnalysis),
		}
		go addFormAnalyticsToCache(formId, formAnalysisResponse)
	}

	// views and time buckets are cheap and always fresh; the rest of the summary rides the cache
	formAnalysisResponse.Summary.Views = views
	formAnalysisResponse.Summary.Sources = sources
	formAnalysisResponse.Summary.Devices = devices
	formAnalysisResponse.Summary.CompletionRate = completionRate(formAnalysisResponse.Summary.Responses, views)
	formAnalysisResponse.Summary.ResponsesOverTime = responsesOverTime

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(formAnalysisResponse, i18n.ToLocalString(ctx, "Form analysis fetched successfully")),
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

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	filter := repository.FormResponsesFilter{FormID: form.ID, WorkspaceID: workspaceId}
	if search := ctx.Query("search"); search != "" {
		filter.Search = search
		filter.SearchFields = formFieldNames(form.FormBody)
	}
	if filter.From, err = parseResponseFilterTime(ctx.Query("from"), false); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid date, use RFC3339 or YYYY-MM-DD"))
	}
	if filter.To, err = parseResponseFilterTime(ctx.Query("to"), true); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid date, use RFC3339 or YYYY-MM-DD"))
	}
	if status := ctx.Query("status"); status != "" {
		if status != "new" && status != "reviewed" && status != "archived" {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid response status"))
		}
		filter.Status = &status
	}
	if assignee := ctx.Query("assignee"); assignee != "" {
		if assignee == "unassigned" {
			unassigned := ""
			filter.AssigneeID = &unassigned
		} else {
			if _, err := uuid.Parse(assignee); err != nil {
				return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid assignee"))
			}
			filter.AssigneeID = &assignee
		}
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	formResponses, err := repository.PaginateFormResponses(ctx.Context(), mongoConn, repository.PaginateFormResponsesParams{
		Limit:  int64(paginationRes.Limit),
		Offset: int64((paginationRes.CurrentPage - 1) * paginationRes.Limit),
		Filter: filter,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	paginationRes.Docs = formResponses

	formResponsesCount, err := repository.CountFormResponses(ctx.Context(), mongoConn, filter)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formResponsesCount
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Form responses fetched successfully")),
	)
}

// formResponseRef resolves the ids and checks the form belongs to this
// workspace, so every response route is tenant-scoped before touching Mongo.
func formResponseRef(ctx *fiber.Ctx) (repository.FormResponseRefParams, error) {
	formId, err := utils.StringToUuid(ctx.Params("formId"))
	if err != nil {
		return repository.FormResponseRefParams{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid form id"))
	}
	responseId, err := utils.StringToObjectID(ctx.Params("responseId"))
	if err != nil {
		return repository.FormResponseRefParams{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid response id"))
	}
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return repository.FormResponseRefParams{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.FormResponseRefParams{}, fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := repository.New(pgConn).GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.FormResponseRefParams{}, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		return repository.FormResponseRefParams{}, fiber.NewError(fiber.StatusInternalServerError)
	}

	return repository.FormResponseRefParams{ResponseID: responseId, FormID: formId, WorkspaceID: workspaceId}, nil
}

func getFormResponse(ctx *fiber.Ctx) error {
	ref, err := formResponseRef(ctx)
	if err != nil {
		return err
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	response, err := repository.GetFormResponseById(ctx.Context(), mongoDb, ref)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown response"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(response, i18n.ToLocalString(ctx, "Form response fetched successfully")),
	)
}

func deleteFormResponse(ctx *fiber.Ctx) error {
	ref, err := formResponseRef(ctx)
	if err != nil {
		return err
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// collect the files this response references before it is hidden
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: ref.FormID, WorkspaceID: ref.WorkspaceID})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	assetIds := []uuid.UUID{}
	if response, err := repository.GetFormResponseById(ctx.Context(), mongoDb, ref); err == nil {
		assetIds = responseAssetIds(form.FormBody, response.Response)
	}

	deleted, err := repository.DeleteFormResponse(ctx.Context(), mongoDb, ref)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown response"))
	}

	// remove an attachment only when no other live response still references
	// it: a submitted answer can name a file that another response owns
	if len(assetIds) > 0 {
		referencedAssets := map[uuid.UUID]bool{}
		if err := repository.ForEachFormResponse(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
			FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
		}, func(other repository.FormResponse) error {
			for _, id := range responseAssetIds(form.FormBody, other.Response) {
				referencedAssets[id] = true
			}
			return nil
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		removableAssets := []repository.Asset{}
		seenAssets := map[uuid.UUID]bool{}
		for _, id := range assetIds {
			if referencedAssets[id] || seenAssets[id] {
				continue
			}
			seenAssets[id] = true
			if asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{ID: id, WorkspaceID: ref.WorkspaceID}); err == nil {
				removableAssets = append(removableAssets, asset)
			}
		}
		assets.DeleteMany(ctx.Context(), queries, removableAssets)
	}

	// the analytics cache would otherwise serve the deleted answer for up to an hour
	go invalidateFormAnalyticsCache(ref.FormID)

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(ref.ResponseID.Hex(), i18n.ToLocalString(ctx, "Form response deleted successfully")),
	)
}

type addFormResponseNoteReqBody struct {
	Note string `json:"note" validate:"required,min=1,max=2000"`
}

func addFormResponseNote(ctx *fiber.Ctx) error {
	ref, err := formResponseRef(ctx)
	if err != nil {
		return err
	}

	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	reqBody := addFormResponseNoteReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	noteId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	note := repository.FormResponseNote{
		ID:          noteId.String(),
		Body:        strings.TrimSpace(reqBody.Note),
		CreatedByID: userId.String(),
		CreatedAt:   time.Now(),
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	added, err := repository.AddFormResponseNote(ctx.Context(), mongoDb, ref, note)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !added {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown response"))
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(note, i18n.ToLocalString(ctx, "Note added successfully")),
	)
}

func deleteFormResponseNote(ctx *fiber.Ctx) error {
	ref, err := formResponseRef(ctx)
	if err != nil {
		return err
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	removed, err := repository.DeleteFormResponseNote(ctx.Context(), mongoDb, ref, ctx.Params("noteId"))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !removed {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown note"))
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(ctx.Params("noteId"), i18n.ToLocalString(ctx, "Note deleted successfully")),
	)
}

type updateFormResponseReqBody struct {
	Status     *string `json:"status" validate:"omitempty,oneof=new reviewed archived"`
	AssigneeID *string `json:"assignee_id"`
}

func updateFormResponse(ctx *fiber.Ctx) error {
	ref, err := formResponseRef(ctx)
	if err != nil {
		return err
	}

	reqBody := updateFormResponseReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if reqBody.Status == nil && reqBody.AssigneeID == nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Nothing to update"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if reqBody.AssigneeID != nil && *reqBody.AssigneeID != "" {
		assigneeId, err := uuid.Parse(*reqBody.AssigneeID)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid assignee"))
		}
		member, err := queries.IsUserWorkspaceMember(ctx.Context(), repository.IsUserWorkspaceMemberParams{
			UserID:      assigneeId,
			WorkspaceID: ref.WorkspaceID,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if !member {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Assignee is not a member of this workspace"))
		}
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	updated, err := repository.UpdateFormResponseMetadata(ctx.Context(), mongoDb, ref, repository.UpdateFormResponseMetadataParams{
		Status:     reqBody.Status,
		AssigneeID: reqBody.AssigneeID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !updated {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown response"))
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(ref.ResponseID.Hex(), i18n.ToLocalString(ctx, "Form response updated successfully")),
	)
}
