package tasks

import (
	"errors"
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	permissionservice "bizMate/internal/services/permissions"
	taskservice "bizMate/internal/services/tasks"

	"github.com/google/uuid"
)

func listTaskLabels(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	labels, err := httpx.QueriesFromContext(r.Context()).ListTaskLabels(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.TaskLabelsFromModels(labels), i18n.ToLocalStringCtx(r.Context(), "Labels fetched successfully")))
	return nil
}

func createTaskLabel(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateTaskLabelReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	label, err := taskservice.CreateLabel(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.LabelCreateInput{
		Name: reqBody.Name, Color: reqBody.Color,
	})
	if err != nil {
		if errors.Is(err, taskservice.ErrInvalidLabel) {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid label name"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(contracts.TaskLabelFromModel(label), i18n.ToLocalStringCtx(r.Context(), "Label created successfully")))
	return nil
}

func deleteTaskLabel(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.DeleteTaskLabelReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if _, err := taskservice.DeleteLabel(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.LabelDeleteInput{ID: reqBody.ID}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Label deleted successfully")))
	return nil
}

func listTaskMemberOptions(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	members, err := httpx.QueriesFromContext(r.Context()).ListWorkspaceMembers(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkspaceMembersFromRows(members), i18n.ToLocalStringCtx(r.Context(), "Members fetched successfully")))
	return nil
}
