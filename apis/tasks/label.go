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

func listTaskLabels(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	labels, err := repository.New(pgConn).ListTaskLabels(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.TaskLabelsFromModels(labels), i18n.ToLocalStringCtx(r.Context(), "Labels fetched successfully")))
	return nil
}

func createTaskLabel(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateTaskLabelReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	name := strings.TrimSpace(reqBody.Name)
	if name == "" || len([]rune(name)) > 50 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid label name"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	label, err := repository.New(pgConn).CreateTaskLabel(r.Context(), repository.CreateTaskLabelParams{
		ID:          id,
		WorkspaceID: workspaceId,
		Name:        name,
		Color:       strings.TrimSpace(reqBody.Color),
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusCreated, utils.SendResponse(contracts.TaskLabelFromModel(label), i18n.ToLocalStringCtx(r.Context(), "Label created successfully")))
	return nil
}

func deleteTaskLabel(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.DeleteTaskLabelReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteTaskLabel(r.Context(), repository.DeleteTaskLabelParams{ID: reqBody.ID, WorkspaceID: workspaceId}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Label deleted successfully")))
	return nil
}

func listTaskMemberOptions(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	members, err := repository.New(pgConn).ListWorkspaceMembers(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.WorkspaceMembersFromRows(members), i18n.ToLocalStringCtx(r.Context(), "Members fetched successfully")))
	return nil
}
