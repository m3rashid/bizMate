package tasks

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	taskservice "bizMate/services/tasks"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"
	"bizMate/workflow"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func createTask(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	input := taskservice.CreateInput{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &input); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	created, err := taskservice.Create(r.Context(), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, input)
	if err != nil {
		switch {
		case errors.Is(err, taskservice.ErrInvalidTitle):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task title"))
		case errors.Is(err, taskservice.ErrInvalidStatus):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
		case errors.Is(err, taskservice.ErrInvalidPriority):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task priority"))
		case errors.Is(err, taskservice.ErrUnknownParent):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown parent task"))
		case errors.Is(err, taskservice.ErrUnknownProject):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		case errors.Is(err, taskservice.ErrUnknownAssignee):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown assignee"))
		case errors.Is(err, taskservice.ErrUnknownLabel):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown label"))
		default:
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	detail, err := loadTaskDetail(r.Context(), repository.New(pgConn), created)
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

	title, ok := taskservice.NormalizeTaskTitle(reqBody.Title)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task title"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	existing, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	existingAssignees, err := queries.ListTaskAssignees(r.Context(), repository.ListTaskAssigneesParams{TaskID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	alreadyAssigned := make(map[uuid.UUID]bool, len(existingAssignees))
	for _, assignee := range existingAssignees {
		alreadyAssigned[assignee.ID] = true
	}
	newlyAssigned := make([]uuid.UUID, 0, len(reqBody.Assignees))
	for _, assignee := range reqBody.Assignees {
		if !alreadyAssigned[assignee] {
			newlyAssigned = append(newlyAssigned, assignee)
		}
	}

	// a field absent from the body keeps its stored value; a field that is present (even as null or empty) replaces it
	status := existing.Status
	if _, present := fields["status"]; present {
		normalized, valid := taskservice.NormalizeTaskStatus(reqBody.Status)
		if !valid {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
		}
		status = normalized
	}
	priority := existing.Priority
	if _, present := fields["priority"]; present {
		normalized, valid := taskservice.NormalizeTaskPriority(reqBody.Priority)
		if !valid {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task priority"))
		}
		priority = normalized
	}
	description := existing.Description
	if _, present := fields["description"]; present {
		description = reqBody.Description
	}
	dueDate := existing.DueDate
	if _, present := fields["due_date"]; present {
		dueDate = taskservice.ToPgTimestamptz(reqBody.DueDate)
	}
	projectID := existing.ProjectID
	if _, present := fields["project_id"]; present {
		if err := taskservice.ValidateProjectID(r.Context(), queries, workspaceId, reqBody.ProjectID); err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		}
		projectID = taskservice.ToPgUUID(reqBody.ProjectID)
	}
	dueDateChanged := existing.DueDate.Valid != dueDate.Valid || (dueDate.Valid && !existing.DueDate.Time.Equal(dueDate.Time))

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.UpdateTask(r.Context(), repository.UpdateTaskParams{
		ID:          existing.ID,
		WorkspaceID: workspaceId,
		Title:       title,
		Description: description,
		Status:      status,
		Priority:    priority,
		DueDate:     dueDate,
		ProjectID:   projectID,
		UpdatedByID: taskservice.ToPgUUID(&userId),
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	if dueDateChanged {
		// a moved deadline deserves fresh due-soon/overdue notices
		if err := txQueries.DeleteTaskReminders(r.Context(), existing.ID); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	if _, present := fields["assignees"]; present {
		if err := taskservice.ReplaceTaskAssignees(r.Context(), txQueries, existing.ID, workspaceId, reqBody.Assignees); err != nil {
			if errors.Is(err, taskservice.ErrUnknownAssignee) {
				return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown assignee"))
			}
			return httpx.NewError(http.StatusInternalServerError)
		}
	}
	if _, present := fields["label_ids"]; present {
		if err := taskservice.ReplaceTaskLabels(r.Context(), txQueries, existing.ID, workspaceId, reqBody.LabelIDs); err != nil {
			if errors.Is(err, taskservice.ErrUnknownLabel) {
				return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown label"))
			}
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	updated, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	notifications.NotifyTaskAssigned(r.Context(), queries, updated, userId, newlyAssigned)
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, taskservice.TaskTriggerPayload("updated", updated, reqBody.Assignees), fmt.Sprintf("task_updated:%s:%d", updated.ID, updated.UpdatedAt.Time.UnixNano()))

	detail, err := loadTaskDetail(r.Context(), queries, updated)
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
	status, ok := taskservice.NormalizeTaskStatus(reqBody.Status)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid task status"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	rows, err := queries.UpdateTaskStatus(r.Context(), repository.UpdateTaskStatusParams{
		ID:          taskId,
		WorkspaceID: workspaceId,
		Status:      status,
		UpdatedByID: taskservice.ToPgUUID(&userId),
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Task not found"))
	}
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, repository.WorkflowTriggerConfig{
		"event":        "status_changed",
		"task_id":      taskId.String(),
		"status":       status,
		"workspace_id": workspaceId.String(),
	}, "task_status:"+taskId.String()+":"+status)

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Task updated successfully")))
	return nil
}

func deleteTask(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	if _, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := queries.DeleteTask(r.Context(), repository.DeleteTaskParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// attachments are files outside Postgres: remove them with the task
	attachments, err := queries.ListTaskAttachments(r.Context(), repository.ListTaskAttachmentsParams{TaskID: taskId, WorkspaceID: workspaceId})
	if err == nil && len(attachments) > 0 {
		deleteTaskAttachmentFiles(r.Context(), queries, workspaceId, attachments)
		for _, attachment := range attachments {
			_ = queries.DeleteTaskAttachment(r.Context(), repository.DeleteTaskAttachmentParams{ID: attachment.ID, TaskID: taskId, WorkspaceID: workspaceId})
		}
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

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
