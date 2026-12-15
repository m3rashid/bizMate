package tasks

import (
	"net/http"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

func addChecklistItem(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	reqBody := contracts.AddChecklistItemReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	text, ok := normalizeChecklistText(reqBody.Text)
	if !ok {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid checklist item"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	item, err := queries.CreateTaskChecklistItem(r.Context(), repository.CreateTaskChecklistItemParams{
		ID:          id,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
		Text:        text,
		Done:        false,
		Position:    reqBody.Position,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusCreated, utils.SendResponse(contracts.TaskChecklistItemFromModel(item), i18n.ToLocalStringCtx(r.Context(), "Checklist item added successfully")))
	return nil
}

func updateChecklistItem(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}
	itemId, err := utils.StringToUuid(r.PathValue("itemId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown checklist item"))
	}

	reqBody := contracts.UpdateChecklistItemReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	text, ok := normalizeChecklistText(reqBody.Text)
	if !ok {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid checklist item"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).UpdateTaskChecklistItem(r.Context(), repository.UpdateTaskChecklistItemParams{
		ID:          itemId,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
		Text:        text,
		Done:        reqBody.Done,
		Position:    reqBody.Position,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Checklist item updated successfully")))
	return nil
}

func deleteChecklistItem(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}
	itemId, err := utils.StringToUuid(r.PathValue("itemId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown checklist item"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteTaskChecklistItem(r.Context(), repository.DeleteTaskChecklistItemParams{
		ID:          itemId,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Checklist item deleted successfully")))
	return nil
}

func normalizeChecklistText(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > maxChecklistTextLength {
		return "", false
	}
	return text, true
}
