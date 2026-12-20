package tasks

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	permissionservice "bizMate/internal/services/permissions"
	"bizMate/internal/services/taskcore"
	taskservice "bizMate/internal/services/tasks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxSavedViewFiltersLength = 4000

func listSavedViews(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	views, err := httpx.QueriesFromContext(r.Context()).ListTaskSavedViews(r.Context(), repository.ListTaskSavedViewsParams{UserID: userId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(views, i18n.ToLocalStringCtx(r.Context(), "Saved views fetched successfully")))
	return nil
}

func createSavedView(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateSavedViewReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	name := strings.TrimSpace(reqBody.Name)
	if name == "" || len([]rune(name)) > 100 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid view name"))
	}
	filters, ok := normalizeSavedViewFilters(reqBody.Filters)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid view filters"))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	view, err := httpx.QueriesFromContext(r.Context()).CreateTaskSavedView(r.Context(), repository.CreateTaskSavedViewParams{
		ID:          id,
		WorkspaceID: workspaceId,
		UserID:      userId,
		Name:        name,
		Filters:     filters,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(view, i18n.ToLocalStringCtx(r.Context(), "Saved view created successfully")))
	return nil
}

func deleteSavedView(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.DeleteSavedViewReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if err := httpx.QueriesFromContext(r.Context()).DeleteTaskSavedView(r.Context(), repository.DeleteTaskSavedViewParams{
		ID:          reqBody.ID,
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Saved view deleted successfully")))
	return nil
}

func bulkUpdateTasks(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.BulkTaskReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if len(reqBody.IDs) == 0 || len(reqBody.IDs) > 100 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Select between 1 and 100 tasks"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	// Maintenance shortcut: bulk edits intentionally skip per-task notifications and workflow
	// triggers; a user who needs automation to run edits tasks one at a time.
	var affected int64
	var err error
	switch reqBody.Action {
	case "status":
		status, ok := taskcore.NormalizeTaskStatus(reqBody.Status)
		if !ok {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
		}
		affected, err = queries.BulkUpdateTaskStatus(r.Context(), repository.BulkUpdateTaskStatusParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			Status:      status,
			UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
		})
	case "priority":
		priority, ok := taskcore.NormalizeTaskPriority(reqBody.Priority)
		if !ok {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task priority"))
		}
		affected, err = queries.BulkUpdateTaskPriority(r.Context(), repository.BulkUpdateTaskPriorityParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			Priority:    priority,
			UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
		})
	case "project":
		if err := taskcore.ValidateProjectID(r.Context(), queries, workspaceId, reqBody.ProjectID); err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		}
		affected, err = queries.BulkUpdateTaskProject(r.Context(), repository.BulkUpdateTaskProjectParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			ProjectID:   taskcore.ToPgUUID(reqBody.ProjectID),
			UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
		})
	default:
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown bulk action"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(affected, i18n.ToLocalStringCtx(r.Context(), "Tasks updated successfully")))
	return nil
}

func bulkDeleteTasks(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.BulkDeleteTasksReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if len(reqBody.IDs) == 0 || len(reqBody.IDs) > 100 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Select between 1 and 100 tasks"))
	}

	// One implementation with single delete: a bulk SQL delete would skip attachment and asset cleanup.
	queries := httpx.QueriesFromContext(r.Context())
	actor := permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}
	var affected int64
	for _, id := range reqBody.IDs {
		if _, err := taskservice.Delete(r.Context(), queries, actor, taskservice.DeleteInput{ID: id}); err != nil {
			if errors.Is(err, taskservice.ErrTaskNotFound) {
				continue
			}
			return httpx.NewError(http.StatusInternalServerError)
		}
		affected++
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(affected, i18n.ToLocalStringCtx(r.Context(), "Tasks deleted successfully")))
	return nil
}

// normalizeSavedViewFilters keeps a stored view a valid JSON object string.
func normalizeSavedViewFilters(raw string) (string, bool) {
	filters := strings.TrimSpace(raw)
	if filters == "" {
		filters = "{}"
	}
	if len(filters) > maxSavedViewFiltersLength || !json.Valid([]byte(filters)) {
		return "", false
	}
	return filters, true
}
