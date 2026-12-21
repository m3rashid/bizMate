package tasks

import (
	"errors"
	"net/http"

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
	"github.com/jackc/pgx/v5"
)

func createTask(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	input := taskcore.CreateInput{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &input); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	created, err := taskservice.Create(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, input)
	if err != nil {
		switch {
		case errors.Is(err, taskcore.ErrInvalidTitle):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task title"))
		case errors.Is(err, taskcore.ErrInvalidStatus):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
		case errors.Is(err, taskcore.ErrInvalidPriority):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task priority"))
		case errors.Is(err, taskcore.ErrUnknownParent):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown parent task"))
		case errors.Is(err, taskcore.ErrUnknownProject):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		case errors.Is(err, taskcore.ErrUnknownAssignee):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown assignee"))
		case errors.Is(err, taskcore.ErrUnknownLabel):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown label"))
		default:
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	detail, err := loadTaskDetail(r.Context(), httpx.QueriesFromContext(r.Context()), created)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Task created successfully")))
	return nil
}

func updateTask(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.UpdateTaskReqBody{}
	fields, err := httpx.ParseBodyAndValidateWithFieldsHTTP(r, &reqBody)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	title, ok := taskcore.NormalizeTaskTitle(reqBody.Title)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task title"))
	}
	input := taskservice.UpdateInput{ID: reqBody.ID, Title: &title}
	if _, present := fields["description"]; present {
		input.Description = &reqBody.Description
	}
	if _, present := fields["status"]; present {
		input.Status = &reqBody.Status
	}
	if _, present := fields["priority"]; present {
		input.Priority = &reqBody.Priority
	}
	if _, present := fields["due_date"]; present {
		input.DueDate = reqBody.DueDate
	}
	if _, present := fields["project_id"]; present {
		input.ProjectID = reqBody.ProjectID
	}
	if _, present := fields["assignees"]; present {
		input.Assignees = &reqBody.Assignees
	}
	if _, present := fields["label_ids"]; present {
		input.LabelIDs = &reqBody.LabelIDs
	}

	updated, err := taskservice.Update(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, input)
	if err != nil {
		switch {
		case errors.Is(err, taskservice.ErrTaskNotFound):
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
		case errors.Is(err, taskcore.ErrInvalidStatus):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
		case errors.Is(err, taskcore.ErrInvalidPriority):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task priority"))
		case errors.Is(err, taskcore.ErrUnknownProject):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		case errors.Is(err, taskcore.ErrUnknownAssignee):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown assignee"))
		case errors.Is(err, taskcore.ErrUnknownLabel):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown label"))
		default:
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	detail, err := loadTaskDetail(r.Context(), httpx.QueriesFromContext(r.Context()), updated)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Task updated successfully")))
	return nil
}

func updateTaskStatus(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	reqBody := contracts.UpdateTaskStatusReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if _, err := taskservice.UpdateStatus(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.StatusInput{ID: taskId, Status: reqBody.Status}); err != nil {
		switch {
		case errors.Is(err, taskservice.ErrTaskNotFound):
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Task not found"))
		case errors.Is(err, taskcore.ErrInvalidStatus):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
		default:
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Task updated successfully")))
	return nil
}

func deleteTask(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	if _, err := taskservice.Delete(r.Context(), httpx.QueriesFromContext(r.Context()), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, taskservice.DeleteInput{ID: taskId}); err != nil {
		if errors.Is(err, taskservice.ErrTaskNotFound) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Task deleted successfully")))
	return nil
}

func getTask(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	task, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	detail, err := loadTaskDetail(r.Context(), queries, task)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Task fetched successfully")))
	return nil
}

func paginateTasks(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	params := taskFiltersFromQuery(r, userId)

	pgRes := httpx.PaginationResponse[contracts.TaskListItem]{}
	pgRes.Page, pgRes.Limit = httpx.ParsePagination(r, 100)

	total, err := queries.CountTasks(r.Context(), repository.CountTasksParams{
		WorkspaceID: workspaceId,
		ProjectID:   params.ProjectID,
		Status:      params.Status,
		AssigneeID:  params.AssigneeID,
		LabelID:     params.LabelID,
		Search:      params.Search,
		DueFrom:     params.DueFrom,
		DueTo:       params.DueTo,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	tasks, err := queries.ListTasks(r.Context(), repository.ListTasksParams{
		WorkspaceID: workspaceId,
		PageLimit:   pgRes.Limit,
		PageOffset:  (pgRes.Page - 1) * pgRes.Limit,
		ProjectID:   params.ProjectID,
		Status:      params.Status,
		AssigneeID:  params.AssigneeID,
		LabelID:     params.LabelID,
		Search:      params.Search,
		DueFrom:     params.DueFrom,
		DueTo:       params.DueTo,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	items, err := loadTaskListItems(r.Context(), queries, workspaceId, tasks)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgRes.Docs = items
	pgRes.TotalDocs = total
	pgRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(pgRes, i18n.ToLocalStringCtx(r.Context(), "Tasks fetched successfully")))
	return nil
}
