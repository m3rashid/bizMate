package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

func updateFormBody(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_formId := r.PathValue("formId")
	formUuid, err := utils.StringToUuid(_formId)
	if err != nil || formUuid == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	reqBody := contracts.FormBodyReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			update_form_body,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if len(reqBody.FormBody) == 0 {
		return utils.NewError(http.StatusBadRequest)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formUuid,
		WorkspaceID: workspaceId,
	})
	if err != nil || form.ID == uuid.Nil {
		go utils.LogError(
			update_form_body,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Form not found"))
	}

	validationErrors := repository.ValidateFormBodyMeta(i18n.LangFromContext(r.Context()), reqBody.FormBody)
	if len(validationErrors) > 0 {
		jsonStr, err := json.Marshal(validationErrors)
		go utils.LogError(
			update_form_body,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": string(jsonStr)},
		)

		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		return utils.NewError(http.StatusBadRequest, string(jsonStr))
	}

	if err = queries.UpdateFormBody(r.Context(), repository.UpdateFormBodyParams{
		ID:          form.ID,
		WorkspaceID: workspaceId,
		FormBody:    reqBody.FormBody,
		SubmitText:  reqBody.SubmitText,
		CancelText:  reqBody.CancelText,
	}); err != nil {
		go utils.LogError(
			update_form_body,
			userEmail,
			workspaceId,
			repository.FormObjectType,
			repository.LogData{"error": err.Error(), "formId": form.ID.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(
		update_form_body,
		userEmail,
		workspaceId,
		repository.FormObjectType,
		repository.LogData{"form_id": form.ID.String()},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Form Body created successfully")))
	return nil
}
