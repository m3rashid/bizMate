package forms

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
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

	err = formservice.UpdateFormBody(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, formUuid, reqBody.FormBody, reqBody.SubmitText, reqBody.CancelText)
	if err != nil {
		var bodyErr *formservice.FormBodyError
		switch {
		case errors.Is(err, formservice.ErrFormNotFound):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Form not found"))
		case errors.As(err, &bodyErr):
			jsonStr, _ := json.Marshal(localizeFormValidationErrors(r.Context(), bodyErr.Groups))
			go jobs.LogError(update_form_body, userEmail, workspaceId, repository.FormObjectType, repository.LogData{"error": string(jsonStr)})
			return httpx.NewError(http.StatusBadRequest, string(jsonStr))
		}
		go jobs.LogErrorFor(update_form_body, userEmail, workspaceId, repository.FormObjectType, err, repository.LogData{"formId": formUuid.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(
		update_form_body,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"form_id": formUuid.String()},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Form Body created successfully")))
	return nil
}
