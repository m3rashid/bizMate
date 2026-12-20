package tasks

import (
	"errors"
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	permissionservice "bizMate/internal/services/permissions"
	taskservice "bizMate/internal/services/tasks"

	"github.com/google/uuid"
)

func addChecklistItem(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	reqBody := contracts.AddChecklistItemReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	item, err := taskservice.AddChecklistItem(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.ChecklistAddInput{
		TaskID: taskId, Text: reqBody.Text, Position: reqBody.Position,
	})
	if err != nil {
		switch {
		case errors.Is(err, taskservice.ErrInvalidChecklist):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid checklist item"))
		case errors.Is(err, taskservice.ErrTaskNotFound):
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
		default:
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(contracts.TaskChecklistItemFromModel(item), i18n.ToLocalStringCtx(r.Context(), "Checklist item added successfully")))
	return nil
}

func updateChecklistItem(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}
	itemId, err := shared.StringToUuid(r.PathValue("itemId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown checklist item"))
	}

	reqBody := contracts.UpdateChecklistItemReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if _, err := taskservice.UpdateChecklistItem(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.ChecklistUpdateInput{
		TaskID: taskId, ItemID: itemId, Text: reqBody.Text, Done: reqBody.Done, Position: reqBody.Position,
	}); err != nil {
		if errors.Is(err, taskservice.ErrInvalidChecklist) {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid checklist item"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Checklist item updated successfully")))
	return nil
}

func deleteChecklistItem(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}
	itemId, err := shared.StringToUuid(r.PathValue("itemId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown checklist item"))
	}

	if _, err := taskservice.DeleteChecklistItem(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.ChecklistDeleteInput{TaskID: taskId, ItemID: itemId}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Checklist item deleted successfully")))
	return nil
}
