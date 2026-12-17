package forms

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	formdomain "bizMate/internal/domain/forms"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

func updateFormBody(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_formId := r.PathValue("formId")
	formUuid, err := shared.StringToUuid(_formId)
	if err != nil || formUuid == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	reqBody := contracts.FormBodyReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(update_form_body, userEmail, workspaceId, repository.FormObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if len(reqBody.FormBody) == 0 {
		return httpx.NewError(http.StatusBadRequest)
	}

	queries := httpx.QueriesFromContext(r.Context())
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formUuid,
		WorkspaceID: workspaceId,
	})
	if err != nil || form.ID == uuid.Nil {
		go jobs.LogErrorFor(update_form_body, userEmail, workspaceId, repository.FormObjectType, err)
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Form not found"))
	}

	validationErrors := formdomain.ValidateFormBodyMeta(reqBody.FormBody)
	if len(validationErrors) > 0 {
		jsonStr, err := json.Marshal(localizeFormValidationErrors(r.Context(), validationErrors))
		go jobs.LogError(
			update_form_body,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": string(jsonStr)},
		)

		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		return httpx.NewError(http.StatusBadRequest, string(jsonStr))
	}

	if err = queries.UpdateFormBody(r.Context(), repository.UpdateFormBodyParams{
		ID:          form.ID,
		WorkspaceID: workspaceId,
		FormBody:    reqBody.FormBody,
		SubmitText:  reqBody.SubmitText,
		CancelText:  reqBody.CancelText,
	}); err != nil {
		go jobs.LogErrorFor(update_form_body, userEmail, workspaceId, repository.FormObjectType, err, repository.LogData{"formId": form.ID.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(
		update_form_body,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"form_id": form.ID.String()},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Form Body created successfully")))
	return nil
}
