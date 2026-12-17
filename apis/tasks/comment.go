package tasks

import (
	"net/http"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
)

func addTaskComment(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	reqBody := contracts.AddTaskCommentReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	body := strings.TrimSpace(reqBody.Body)
	if body == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Comment cannot be empty"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	task, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	comment, err := queries.CreateTaskComment(r.Context(), repository.CreateTaskCommentParams{
		ID:          id,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
		Body:        body,
		CreatedByID: userId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	assignees, err := queries.ListTaskAssignees(r.Context(), repository.ListTaskAssigneesParams{TaskID: taskId, WorkspaceID: workspaceId})
	if err == nil {
		assigneeIds := make([]uuid.UUID, 0, len(assignees))
		for _, assignee := range assignees {
			assigneeIds = append(assigneeIds, assignee.ID)
		}
		notifications.NotifyTaskComment(r.Context(), queries, task, userId, assigneeIds, comment.ID)
	}

	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(comment, i18n.ToLocalStringCtx(r.Context(), "Comment added successfully")))
	return nil
}

func deleteTaskComment(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}
	commentId, err := shared.StringToUuid(r.PathValue("commentId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown comment"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteTaskComment(r.Context(), repository.DeleteTaskCommentParams{
		ID:          commentId,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Comment deleted successfully")))
	return nil
}
