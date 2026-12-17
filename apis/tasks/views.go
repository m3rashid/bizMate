package tasks

import (
	"encoding/json"
	"net/http"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	taskservice "bizMate/services/tasks"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxSavedViewFiltersLength = 4000

func listSavedViews(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	views, err := repository.New(pgConn).ListTaskSavedViews(r.Context(), repository.ListTaskSavedViewsParams{UserID: userId, WorkspaceID: workspaceId})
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	view, err := repository.New(pgConn).CreateTaskSavedView(r.Context(), repository.CreateTaskSavedViewParams{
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteTaskSavedView(r.Context(), repository.DeleteTaskSavedViewParams{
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	var affected int64
	switch reqBody.Action {
	case "status":
		status, ok := taskservice.NormalizeTaskStatus(reqBody.Status)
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
		priority, ok := taskservice.NormalizeTaskPriority(reqBody.Priority)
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
		if err := taskservice.ValidateProjectID(r.Context(), queries, workspaceId, reqBody.ProjectID); err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		}
		affected, err = queries.BulkUpdateTaskProject(r.Context(), repository.BulkUpdateTaskProjectParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			ProjectID:   taskservice.ToPgUUID(reqBody.ProjectID),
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
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	affected, err := repository.New(pgConn).BulkDeleteTasks(r.Context(), repository.BulkDeleteTasksParams{
		Column1:     reqBody.IDs,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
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
