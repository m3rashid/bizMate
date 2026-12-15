package forms

import (
	"bizMate/apis/notifications"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// getFormForResponseRecheck is a var so tests can simulate a database error
// exactly at the post-save re-check.
var getFormForResponseRecheck = func(ctx context.Context, queries *repository.Queries, form repository.Form) error {
	_, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: form.ID, WorkspaceID: form.WorkspaceID})
	return err
}

func submitFormResponse(w http.ResponseWriter, r *http.Request) error {
	formId := r.PathValue("formId")
	formUid, err := utils.StringToUuid(formId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	// submissions are public: the workspace comes from the URL, not the token
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.FormResponseReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil || formId == "" {
		go utils.LogError(
			create_form_response,
			userEmail,
			uuid.Nil,
			repository.FormResponsesObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	// a hidden field real people never see: only bots fill it
	if reqBody.Honeypot != "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid submission"))
	}
	delete(reqBody.Responses, "_hp")

	deviceIp := utils.GetDeviceIPHTTP(r)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formUid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		go utils.LogError(
			create_form_response,
			userEmail,
			uuid.Nil,
			repository.FormResponsesObjectType,
			repository.LogData{"error": err.Error()},
		)
		utils.SendStatus(w, http.StatusInternalServerError)
		return nil
	}

	if form.ID == uuid.Nil {
		utils.SendStatus(w, http.StatusInternalServerError)
		return nil
	}

	if form.Active == nil || !*form.Active {
		return utils.NewError(http.StatusTooEarly, i18n.ToLocalStringCtx(r.Context(), "Form is not active"))
	}

	if form.ClosesAt.Valid && time.Now().After(form.ClosesAt.Time) {
		return utils.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is closed"))
	}

	if (form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses) && userId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}

	if validationErrors := validateFormResponses(i18n.LangFromContext(r.Context()), form.FormBody, reqBody.Responses); len(validationErrors) > 0 {
		return utils.NewError(http.StatusBadRequest, strings.Join(validationErrors, "; "))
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
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
		}
		if _, err := utils.ValidateForAttach(r.Context(), queries, assetId, form.WorkspaceID); err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
		}
	}

	answersHash := responseAnswersHash(reqBody.Responses)
	responseScope := repository.GetAllFormResponsesParams{FormID: form.ID, WorkspaceID: form.WorkspaceID}

	// a form that allows edits updates the responder's earlier answer instead
	// of piling up a second response
	if form.AllowResponseUpdate && userId != uuid.Nil {
		existing, err := repository.FindLatestUserFormResponse(r.Context(), queries, responseScope, userId)
		if err == nil {
			var updatedEmail *string
			if form.OneResponsePerEmail {
				email := findResponseEmail(form.FormBody, reqBody.Responses)
				if email == "" {
					return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "An email answer is required for this form"))
				}
				updatedEmail = &email
			}
			updated, err := repository.UpdateFormResponseAnswers(r.Context(), queries, repository.FormResponseRefParams{
				ResponseID: existing.ID, FormID: form.ID, WorkspaceID: form.WorkspaceID,
			}, reqBody.Responses, answersHash, updatedEmail)
			if err != nil {
				if isDuplicateKey(err) {
					return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "You have already responded to this form"))
				}
				return utils.NewError(http.StatusInternalServerError)
			}
			if !updated {
				return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
			}
			if assetIds := responseAssetIds(form.FormBody, reqBody.Responses); len(assetIds) > 0 {
				if err := utils.AttachMany(r.Context(), queries, assetIds, form.WorkspaceID); err != nil {
					go utils.LogError(create_form_response, userEmail, form.WorkspaceID, repository.FormResponsesObjectType,
						repository.LogData{"error": "could not attach files to the edited response: " + err.Error()})
				}
			}
			clearDraft(r, form, reqBody.DraftToken)
			go invalidateFormAnalyticsCache(form.ID)
			go workflow.Dispatch(context.Background(), form.WorkspaceID, workflow.TriggerFormResponse, repository.WorkflowTriggerConfig{
				"event":        "updated",
				"form_id":      form.ID.String(),
				"form_title":   form.Title,
				"response_id":  existing.ID.String(),
				"response":     reqBody.Responses,
				"workspace_id": form.WorkspaceID.String(),
			}, "form_response_updated:"+existing.ID.String()+":"+answersHash)
			utils.SendJSON(w, http.StatusOK, utils.SendResponse(existing.ID.String(), i18n.ToLocalStringCtx(r.Context(), "Response updated successfully")))
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusInternalServerError)
		}
	}

	// cap only new responses: an edit adds none
	// shortcut: the cap is checked before insert, so two simultaneous
	// submissions can both pass it by one; revisit with an atomic counter.
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(r.Context(), queries, repository.GetFormResponsesCountParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if existingResponses >= int64(form.MaxResponses) {
			return utils.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is no longer accepting responses"))
		}
	}

	// flag an answer set that was already submitted, but keep the response
	var duplicateOf *string
	if existing, err := repository.FindFormResponseByAnswersHash(r.Context(), queries, responseScope, answersHash); err == nil {
		duplicate := existing.ID.String()
		duplicateOf = &duplicate
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusInternalServerError)
	}

	// Keep the count check for historical responses; the unique Postgres index closes the race.
	var singleResponseUserID *string
	if (form.AllowMultipleResponses == nil || !*form.AllowMultipleResponses) && userId != uuid.Nil {
		existingResponses, err := repository.GetUserFormResponsesCount(r.Context(), queries, repository.GetAllFormResponsesParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		}, userId)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if existingResponses > 0 {
			return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "You have already responded to this form"))
		}
		userID := userId.String()
		singleResponseUserID = &userID
	}

	var singleResponseEmail *string
	if form.OneResponsePerEmail {
		email := findResponseEmail(form.FormBody, reqBody.Responses)
		if email == "" {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "An email answer is required for this form"))
		}
		singleResponseEmail = &email
	}

	responseID, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	formResponse := repository.CreateFormResponseParams{
		ID:                   responseID,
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

	savedResponse, err := repository.CreateFormResponse(r.Context(), queries, formResponse)
	if err != nil {
		if isDuplicateKey(err) {
			return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "You have already responded to this form"))
		}
		go utils.LogError(
			create_form_response,
			userEmail,
			form.WorkspaceID,
			repository.FormResponsesObjectType,
			repository.LogData{"error": err.Error(), "form_id": form.ID.String()},
		)
		return utils.NewError(http.StatusInternalServerError, i18n.ToLocalStringCtx(r.Context(), "Could not save response"))
	}

	clearDraft(r, form, reqBody.DraftToken)

	// pin the uploaded assets to the stored response: they now live and die
	// with it
	if assetIds := responseAssetIds(form.FormBody, reqBody.Responses); len(assetIds) > 0 {
		if err := utils.AttachMany(r.Context(), queries, assetIds, form.WorkspaceID); err != nil {
			go utils.LogError(create_form_response, userEmail, form.WorkspaceID, repository.FormResponsesObjectType,
				repository.LogData{"error": "could not attach files to the response: " + err.Error(), "form_id": form.ID.String()})
		}
	}

	// The form can be deleted while this response is being saved: deleteFormById
	// hides the form before purging responses, so the purge can miss an insert
	// that lands after it. Re-check the form and remove the response if it is
	// gone; when it is gone every remaining response of that form is condemned,
	// so re-running the idempotent purge is the cleanup.
	if err := getFormForResponseRecheck(r.Context(), queries, form); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if cleanupErr := repository.DeleteFormResponsesByFormId(r.Context(), queries, repository.GetAllFormResponsesParams{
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
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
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
	notifications.NotifyFormResponse(r.Context(), queries, form, responseID.String(), extraRecipients)
	go workflow.Dispatch(context.Background(), form.WorkspaceID, workflow.TriggerFormResponse, repository.WorkflowTriggerConfig{
		"event":           "created",
		"form_id":         form.ID.String(),
		"form_title":      form.Title,
		"response_id":     responseID.String(),
		"response":        reqBody.Responses,
		"workspace_id":    form.WorkspaceID.String(),
		"submitted_by_id": userId.String(),
	}, "form_response:"+responseID.String())

	go utils.LogInfo(
		create_form_response,
		userEmail,
		form.WorkspaceID,
		repository.FormResponsesObjectType,
		repository.LogData{"formId": form.ID.String(), "response_id": savedResponse.ID},
	)
	utils.SendJSON(w, http.StatusCreated, utils.SendResponse(savedResponse.ID, i18n.ToLocalStringCtx(r.Context(), "Response submitted successfully")))
	return nil
}

func getFormResponseCount(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest)
	}

	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	formResponsesCount, err := repository.GetFormResponsesCount(r.Context(), repository.New(pgConn), repository.GetFormResponsesCountParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(formResponsesCount, i18n.ToLocalStringCtx(r.Context(), "Response count fetched successfully")))
	return nil
}

func getFormResponseAnalysis(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	if _formId == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil || userId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}

	formId, err := utils.StringToUuid(_formId)
	if err != nil || formId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	query := repository.New(pgConn)
	form, err := query.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	views, sources, devices, err := repository.GetFormViewStats(r.Context(), mongoDb, formId, workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// buckets depend on the viewer's timezone, so they never ride the cache
	responsesByDay, err := repository.GetFormResponsesByDay(
		r.Context(),
		query,
		repository.GetAllFormResponsesParams{FormID: formId, WorkspaceID: form.WorkspaceID},
		r.URL.Query().Get("timezone"),
	)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
		err = repository.ForEachFormResponse(r.Context(), query, repository.GetAllFormResponsesParams{
			FormID:      formId,
			WorkspaceID: form.WorkspaceID,
		}, func(response repository.FormResponseView) error {
			addFormResponseToAnalysis(formAnalysis, response)
			addShownToAnalysis(formAnalysis, form.FormBody, response.Response)
			counters.add(response, formAnalysis)
			return nil
		})
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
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

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(formAnalysisResponse, i18n.ToLocalStringCtx(r.Context(), "Form analysis fetched successfully")))
	return nil
}

func paginateFormResponses(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	formId, err := utils.StringToUuid(_formId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest)
	}

	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	paginationRes := utils.PaginationResponse[contracts.FormResponse]{}
	if err := paginationRes.ParseQueryHTTP(r, 50); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	filter := repository.FormResponsesFilter{FormID: form.ID, WorkspaceID: workspaceId}
	if search := r.URL.Query().Get("search"); search != "" {
		filter.Search = search
		filter.SearchFields = formFieldNames(form.FormBody)
	}
	if filter.From, err = parseResponseFilterTime(r.URL.Query().Get("from"), false); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
	}
	if filter.To, err = parseResponseFilterTime(r.URL.Query().Get("to"), true); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
	}
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "new" && status != "reviewed" && status != "archived" {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid response status"))
		}
		filter.Status = &status
	}
	if assignee := r.URL.Query().Get("assignee"); assignee != "" {
		if assignee == "unassigned" {
			unassigned := ""
			filter.AssigneeID = &unassigned
		} else {
			if _, err := uuid.Parse(assignee); err != nil {
				return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid assignee"))
			}
			filter.AssigneeID = &assignee
		}
	}

	formResponses, err := repository.PaginateFormResponses(r.Context(), queries, repository.PaginateFormResponsesParams{
		Limit:  int64(paginationRes.Limit),
		Offset: int64((paginationRes.Page - 1) * paginationRes.Limit),
		Filter: filter,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	paginationRes.Docs = contracts.FormResponsesFromViews(formResponses)

	formResponsesCount, err := repository.CountFormResponses(r.Context(), queries, filter)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formResponsesCount
	paginationRes.BuildPaginationResponse()

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Form responses fetched successfully")))
	return nil
}

// formResponseRef resolves the ids and checks the form belongs to this
// workspace, so every response route is tenant-scoped before touching Mongo.
func formResponseRef(r *http.Request) (repository.FormResponseRefParams, error) {
	formId, err := utils.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return repository.FormResponseRefParams{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return repository.FormResponseRefParams{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.FormResponseRefParams{}, utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.FormResponseRefParams{}, utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return repository.FormResponseRefParams{}, utils.NewError(http.StatusInternalServerError)
	}
	responseId, err := repository.ResolveFormResponseID(r.Context(), queries, formId, workspaceId, r.PathValue("responseId"))
	if err != nil {
		return repository.FormResponseRefParams{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid response id"))
	}

	return repository.FormResponseRefParams{ResponseID: responseId, FormID: formId, WorkspaceID: workspaceId}, nil
}

func getFormResponse(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	response, err := repository.GetFormResponseById(r.Context(), repository.New(pgConn), ref)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.FormResponseFromView(response), i18n.ToLocalStringCtx(r.Context(), "Form response fetched successfully")))
	return nil
}

func deleteFormResponse(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	// collect the files this response references before it is hidden
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: ref.FormID, WorkspaceID: ref.WorkspaceID})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	assetIds := []uuid.UUID{}
	if response, err := repository.GetFormResponseById(r.Context(), queries, ref); err == nil {
		assetIds = responseAssetIds(form.FormBody, response.Response)
	}

	deleted, err := repository.DeleteFormResponse(r.Context(), queries, ref)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !deleted {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
	}

	// remove an attachment only when no other live response still references
	// it: a submitted answer can name a file that another response owns
	if len(assetIds) > 0 {
		referencedAssets := map[uuid.UUID]bool{}
		if err := repository.ForEachFormResponse(r.Context(), queries, repository.GetAllFormResponsesParams{
			FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
		}, func(other repository.FormResponseView) error {
			for _, id := range responseAssetIds(form.FormBody, other.Response) {
				referencedAssets[id] = true
			}
			return nil
		}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}

		removableAssets := []repository.Asset{}
		seenAssets := map[uuid.UUID]bool{}
		for _, id := range assetIds {
			if referencedAssets[id] || seenAssets[id] {
				continue
			}
			seenAssets[id] = true
			if asset, err := queries.GetAsset(r.Context(), repository.GetAssetParams{ID: id, WorkspaceID: ref.WorkspaceID}); err == nil {
				removableAssets = append(removableAssets, asset)
			}
		}
		utils.DeleteMany(r.Context(), queries, removableAssets)
	}

	// the analytics cache would otherwise serve the deleted answer for up to an hour
	go invalidateFormAnalyticsCache(ref.FormID)

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(ref.ResponseID.String(), i18n.ToLocalStringCtx(r.Context(), "Form response deleted successfully")))
	return nil
}

func addFormResponseNote(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	reqBody := contracts.AddFormResponseNoteReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	noteId, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	note := repository.FormResponseNote{
		ID:          noteId.String(),
		Body:        strings.TrimSpace(reqBody.Note),
		CreatedByID: userId.String(),
		CreatedAt:   time.Now(),
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	added, err := repository.AddFormResponseNote(r.Context(), repository.New(pgConn), ref, note)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !added {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(note, i18n.ToLocalStringCtx(r.Context(), "Note added successfully")))
	return nil
}

func deleteFormResponseNote(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	removed, err := repository.DeleteFormResponseNote(r.Context(), repository.New(pgConn), ref, r.PathValue("noteId"))
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !removed {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown note"))
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(r.PathValue("noteId"), i18n.ToLocalStringCtx(r.Context(), "Note deleted successfully")))
	return nil
}

func updateFormResponse(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	reqBody := contracts.UpdateFormResponseReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.Status == nil && reqBody.AssigneeID == nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Nothing to update"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if reqBody.AssigneeID != nil && *reqBody.AssigneeID != "" {
		assigneeId, err := uuid.Parse(*reqBody.AssigneeID)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid assignee"))
		}
		member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
			UserID:      assigneeId,
			WorkspaceID: ref.WorkspaceID,
		})
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if !member {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Assignee is not a member of this workspace"))
		}
	}

	updated, err := repository.UpdateFormResponseMetadata(r.Context(), queries, ref, repository.UpdateFormResponseMetadataParams{
		Status:     reqBody.Status,
		AssigneeID: reqBody.AssigneeID,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !updated {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(ref.ResponseID.String(), i18n.ToLocalStringCtx(r.Context(), "Form response updated successfully")))
	return nil
}
