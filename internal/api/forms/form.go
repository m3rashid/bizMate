package forms

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	formservice "bizMate/internal/services/forms"
	permissionservice "bizMate/internal/services/permissions"
	"encoding/json"
	"errors"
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

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}

	id, err := formservice.CreateForm(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, formservice.CreateInput{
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
	})
	if err != nil {
		var bodyErr *formservice.FormBodyError
		switch {
		case errors.Is(err, formservice.ErrInvalidFormTitle):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Title")+i18n.ToLocalStringCtx(r.Context(), "is required"))
		case errors.As(err, &bodyErr):
			jsonStr, marshalErr := json.Marshal(localizeFormValidationErrors(r.Context(), bodyErr.Groups))
			if marshalErr != nil {
				return httpx.NewError(http.StatusInternalServerError)
			}
			return httpx.NewError(http.StatusBadRequest, string(jsonStr))
		case errors.Is(err, formservice.ErrInvalidFormField):
			return httpx.NewError(http.StatusBadRequest)
		}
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

	queries := httpx.QueriesFromContext(r.Context())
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

	queries := httpx.QueriesFromContext(r.Context())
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

	closesAt := pgtype.Timestamptz{}
	if reqBody.ClosesAt != nil {
		closesAt = pgtype.Timestamptz{Time: *reqBody.ClosesAt, Valid: true}
	}
	var rules *model.FormNotificationRuleList
	if reqBody.NotificationRules != nil {
		rules = &reqBody.NotificationRules
	}

	_, err := formservice.UpdateForm(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, formservice.UpdateInput{
		ID:                      reqBody.ID,
		Title:                   &reqBody.Title,
		Description:             &reqBody.Description,
		Active:                  reqBody.Active,
		SendResponseEmail:       reqBody.SendResponseEmail,
		AllowAnonymousResponses: reqBody.AllowAnonymousResponses,
		AllowMultipleResponses:  reqBody.AllowMultipleResponses,
		SubmitText:              &reqBody.SubmitText,
		CancelText:              &reqBody.CancelText,
		LogoUrl:                 &reqBody.LogoUrl,
		PrimaryColor:            &reqBody.PrimaryColor,
		ThankYouMessage:         &reqBody.ThankYouMessage,
		RedirectUrl:             &reqBody.RedirectUrl,
		MaxResponses:            &reqBody.MaxResponses,
		ClosesAt:                &closesAt,
		OneResponsePerEmail:     &reqBody.OneResponsePerEmail,
		AllowResponseUpdate:     &reqBody.AllowResponseUpdate,
		NotificationRules:       rules,
	})
	if err != nil {
		var bodyErr *formservice.FormBodyError
		var rulesErr *formservice.NotificationRulesError
		switch {
		case errors.Is(err, formservice.ErrFormNotFound):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Form not found"))
		case errors.Is(err, formservice.ErrInvalidFormTitle):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Title")+i18n.ToLocalStringCtx(r.Context(), "is required"))
		case errors.Is(err, formservice.ErrInvalidFormField):
			return httpx.NewError(http.StatusBadRequest)
		case errors.As(err, &bodyErr):
			jsonStr, _ := json.Marshal(localizeFormValidationErrors(r.Context(), bodyErr.Groups))
			return httpx.NewError(http.StatusBadRequest, string(jsonStr))
		case errors.As(err, &rulesErr):
			jsonStr, _ := json.Marshal(localizeFormValidationErrorList(r.Context(), rulesErr.Errors))
			return httpx.NewError(http.StatusBadRequest, string(jsonStr))
		}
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

	if err := formservice.DeleteForm(r.Context(), httpx.QueriesFromContext(r.Context()), workspaceId, formId, purgeFormResponsesByFormId); err != nil {
		go jobs.LogErrorFor(delete_form, userEmail, workspaceId, repository.FormObjectType, err, repository.LogData{"formId": formId.String()})
		return httpx.NewError(http.StatusInternalServerError)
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
