package forms

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	formdomain "bizMate/internal/domain/forms"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/platform/storage"
	formservice "bizMate/internal/services/forms"
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// getFormForResponseRecheck is a var so tests can simulate a database error at the post-save re-check.
var getFormForResponseRecheck = func(ctx context.Context, queries *repository.Queries, form repository.Form) error {
	_, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: form.ID, WorkspaceID: form.WorkspaceID})
	return err
}

func submitFormResponse(w http.ResponseWriter, r *http.Request) error {
	formId := r.PathValue("formId")
	formUid, err := shared.StringToUuid(formId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	// submissions are public: the workspace comes from the URL, not the token
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.FormResponseReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil || formId == "" {
		go jobs.LogErrorFor(create_form_response, userEmail, uuid.Nil, repository.FormResponsesObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	// a hidden field real people never see: only bots fill it
	if reqBody.Honeypot != "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid submission"))
	}
	delete(reqBody.Responses, "_hp")

	result, err := formservice.SubmitResponse(r.Context(), httpx.QueriesFromContext(r.Context()), formservice.SubmitInput{
		FormID:      formUid,
		WorkspaceID: workspaceId,
		UserID:      userId,
		UserEmail:   userEmail,
		DeviceIP:    httpx.ClientIP(r),
		DraftKey:    draftKey(r, reqBody.DraftToken),
		Lang:        i18n.LangFromContext(r.Context()),
		Responses:   reqBody.Responses,
		Recheck:     getFormForResponseRecheck,
	})
	if err != nil {
		var submitErr *formservice.SubmitError
		if errors.As(err, &submitErr) {
			switch submitErr.Code {
			case formservice.SubmitFormNotFound:
				return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
			case formservice.SubmitFormInactive:
				return httpx.NewError(http.StatusTooEarly, i18n.ToLocalStringCtx(r.Context(), "Form is not active"))
			case formservice.SubmitFormClosed:
				return httpx.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is closed"))
			case formservice.SubmitUnauthorized:
				return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
			case formservice.SubmitInvalidResponse:
				return httpx.NewError(http.StatusBadRequest, submitErr.Message)
			case formservice.SubmitUnknownFile:
				return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
			case formservice.SubmitResponseMissing:
				return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
			case formservice.SubmitAlreadyAnswered:
				return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "You have already responded to this form"))
			case formservice.SubmitNoResponsesLeft:
				return httpx.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is no longer accepting responses"))
			case formservice.SubmitEmailRequired:
				return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "An email answer is required for this form"))
			case formservice.SubmitSaveFailed:
				return httpx.NewError(http.StatusInternalServerError, i18n.ToLocalStringCtx(r.Context(), "Could not save response"))
			}
		}
		go jobs.LogErrorFor(create_form_response, userEmail, workspaceId, repository.FormResponsesObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	// live analytics: a new or edited response must not be served from the cached analysis
	go invalidateFormAnalyticsCache(formUid)
	if result.Updated {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(result.ResponseID.String(), i18n.ToLocalStringCtx(r.Context(), "Response updated successfully")))
		return nil
	}
	go jobs.LogInfo(
		create_form_response,
		userEmail,
		workspaceId,
		repository.FormResponsesObjectType,
		repository.LogData{"formId": formUid.String(), "response_id": result.ResponseID},
	)
	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(result.ResponseID, i18n.ToLocalStringCtx(r.Context(), "Response submitted successfully")))
	return nil
}

func getFormResponseCount(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	formId, err := shared.StringToUuid(_formId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())

	formResponsesCount, err := repository.GetFormResponsesCount(r.Context(), httpx.QueriesFromContext(r.Context()), repository.GetFormResponsesCountParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(formResponsesCount, i18n.ToLocalStringCtx(r.Context(), "Response count fetched successfully")))
	return nil
}

func getFormResponseAnalysis(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	if _formId == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil || userId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}

	formId, err := shared.StringToUuid(_formId)
	if err != nil || formId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	query := httpx.QueriesFromContext(r.Context())
	form, err := query.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	views, sources, devices, err := mongostore.GetFormViewStats(r.Context(), mongoDb, formId, workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// buckets depend on the viewer's timezone, so they never ride the cache
	responsesByDay, err := repository.GetFormResponsesByDay(
		r.Context(),
		query,
		repository.GetAllFormResponsesParams{FormID: formId, WorkspaceID: form.WorkspaceID},
		r.URL.Query().Get("timezone"),
	)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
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
			return httpx.NewError(http.StatusInternalServerError)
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

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(formAnalysisResponse, i18n.ToLocalStringCtx(r.Context(), "Form analysis fetched successfully")))
	return nil
}

func paginateFormResponses(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	formId, err := shared.StringToUuid(_formId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	paginationRes := httpx.PaginationResponse[contracts.FormResponse]{}
	paginationRes.ParseQueryHTTP(r, 50)

	queries := httpx.QueriesFromContext(r.Context())
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	filter := repository.FormResponsesFilter{FormID: form.ID, WorkspaceID: workspaceId}
	if search := r.URL.Query().Get("search"); search != "" {
		filter.Search = search
		filter.SearchFields = formFieldNames(form.FormBody)
	}
	if filter.From, err = formdomain.ParseResponseFilterTime(r.URL.Query().Get("from"), false); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
	}
	if filter.To, err = formdomain.ParseResponseFilterTime(r.URL.Query().Get("to"), true); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
	}
	if status := r.URL.Query().Get("status"); status != "" {
		normalized, ok := formdomain.NormalizeResponseStatus(status)
		if !ok {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid response status"))
		}
		filter.Status = &normalized
	}
	if assignee := r.URL.Query().Get("assignee"); assignee != "" {
		if assignee == "unassigned" {
			unassigned := ""
			filter.AssigneeID = &unassigned
		} else {
			if _, err := uuid.Parse(assignee); err != nil {
				return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid assignee"))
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
		return httpx.NewError(http.StatusInternalServerError)
	}
	paginationRes.Docs = contracts.FormResponsesFromViews(formResponses)

	formResponsesCount, err := repository.CountFormResponses(r.Context(), queries, filter)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = formResponsesCount
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Form responses fetched successfully")))
	return nil
}

// formResponseRef resolves ids and checks the form belongs here, so response routes are tenant-scoped before Mongo.
func formResponseRef(r *http.Request) (repository.FormResponseRefParams, error) {
	formId, err := shared.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return repository.FormResponseRefParams{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return repository.FormResponseRefParams{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	if _, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.FormResponseRefParams{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return repository.FormResponseRefParams{}, httpx.NewError(http.StatusInternalServerError)
	}
	responseId, err := repository.ResolveFormResponseID(r.Context(), queries, formId, workspaceId, r.PathValue("responseId"))
	if err != nil {
		return repository.FormResponseRefParams{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid response id"))
	}

	return repository.FormResponseRefParams{ResponseID: responseId, FormID: formId, WorkspaceID: workspaceId}, nil
}

func getFormResponse(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	response, err := repository.GetFormResponseById(r.Context(), httpx.QueriesFromContext(r.Context()), ref)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.FormResponseFromView(response), i18n.ToLocalStringCtx(r.Context(), "Form response fetched successfully")))
	return nil
}

func deleteFormResponse(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	// collect the files this response references before it is hidden
	queries := httpx.QueriesFromContext(r.Context())
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: ref.FormID, WorkspaceID: ref.WorkspaceID})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	assetIds := []uuid.UUID{}
	if response, err := repository.GetFormResponseById(r.Context(), queries, ref); err == nil {
		assetIds = formservice.ResponseAssetIDs(form.FormBody, response.Response)
	}

	deleted, err := repository.DeleteFormResponse(r.Context(), queries, ref)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !deleted {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
	}

	// remove an attachment only when no other live response references it: an answer can name a file another response owns
	if len(assetIds) > 0 {
		referencedAssets := map[uuid.UUID]bool{}
		if err := repository.ForEachFormResponse(r.Context(), queries, repository.GetAllFormResponsesParams{
			FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
		}, func(other repository.FormResponseView) error {
			for _, id := range formservice.ResponseAssetIDs(form.FormBody, other.Response) {
				referencedAssets[id] = true
			}
			return nil
		}); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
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
		storage.DeleteMany(r.Context(), queries, removableAssets)
	}

	// the analytics cache would otherwise serve the deleted answer for up to an hour
	go invalidateFormAnalyticsCache(ref.FormID)

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(ref.ResponseID.String(), i18n.ToLocalStringCtx(r.Context(), "Form response deleted successfully")))
	return nil
}

func addFormResponseNote(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	reqBody := contracts.AddFormResponseNoteReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	noteId, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	note := repository.FormResponseNote{
		ID:          noteId.String(),
		Body:        strings.TrimSpace(reqBody.Note),
		CreatedByID: userId.String(),
		CreatedAt:   time.Now(),
	}

	added, err := repository.AddFormResponseNote(r.Context(), httpx.QueriesFromContext(r.Context()), ref, note)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !added {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(note, i18n.ToLocalStringCtx(r.Context(), "Note added successfully")))
	return nil
}

func deleteFormResponseNote(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	removed, err := repository.DeleteFormResponseNote(r.Context(), httpx.QueriesFromContext(r.Context()), ref, r.PathValue("noteId"))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !removed {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown note"))
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(r.PathValue("noteId"), i18n.ToLocalStringCtx(r.Context(), "Note deleted successfully")))
	return nil
}

func updateFormResponse(w http.ResponseWriter, r *http.Request) error {
	ref, err := formResponseRef(r)
	if err != nil {
		return err
	}

	reqBody := contracts.UpdateFormResponseReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.Status == nil && reqBody.AssigneeID == nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Nothing to update"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	if reqBody.AssigneeID != nil && *reqBody.AssigneeID != "" {
		assigneeId, err := uuid.Parse(*reqBody.AssigneeID)
		if err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid assignee"))
		}
		member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
			UserID:      assigneeId,
			WorkspaceID: ref.WorkspaceID,
		})
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		if !member {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Assignee is not a member of this workspace"))
		}
	}

	updated, err := repository.UpdateFormResponseMetadata(r.Context(), queries, ref, repository.UpdateFormResponseMetadataParams{
		Status:     reqBody.Status,
		AssigneeID: reqBody.AssigneeID,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !updated {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(ref.ResponseID.String(), i18n.ToLocalStringCtx(r.Context(), "Form response updated successfully")))
	return nil
}
