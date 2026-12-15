package tasks

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"bizMate/apis/permissions"
	"bizMate/repository"
	taskservice "bizMate/services/tasks"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(
		mux,
		"GET "+initialRoute+"/all",
		utils.Handler(paginateTasks),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/one/{taskId}",
		utils.Handler(getTask),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/labels/all",
		utils.Handler(listTaskLabels),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/meta/members",
		utils.Handler(listTaskMemberOptions),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/views/all",
		utils.Handler(listSavedViews),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/views/create",
		utils.Handler(createSavedView),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/views/delete",
		utils.Handler(deleteSavedView),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/bulk",
		utils.Handler(bulkUpdateTasks),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/bulk-delete",
		utils.Handler(bulkDeleteTasks),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/export",
		utils.Handler(exportTasks),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelExport),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/import",
		utils.Handler(importTasks),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/create",
		utils.Handler(createTask),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/update",
		utils.Handler(updateTask),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/delete/{taskId}",
		utils.Handler(deleteTask),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/labels/create",
		utils.Handler(createTaskLabel),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/labels/delete",
		utils.Handler(deleteTaskLabel),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	// status, comments, checklist and attachments share one pattern: registering
	// them separately would conflict with /delete/{taskId} in ServeMux
	utils.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/{action}",
		utils.Handler(taskAction),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/{taskId}/attachments/{attachmentId}/download",
		utils.Handler(downloadTaskAttachment),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/{taskId}/attachments/{attachmentId}/thumbnail",
		utils.Handler(downloadTaskAttachmentThumbnail),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/comments/{commentId}/delete",
		utils.Handler(deleteTaskComment),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/checklist/{itemId}/update",
		utils.Handler(updateChecklistItem),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/checklist/{itemId}/delete",
		utils.Handler(deleteChecklistItem),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/attachments/upload-url",
		utils.Handler(createTaskAttachmentUploadUrl),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/attachments/{attachmentId}/delete",
		utils.Handler(deleteTaskAttachmentHandler),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)
}

func taskAction(w http.ResponseWriter, r *http.Request) error {
	switch r.PathValue("action") {
	case "status":
		return updateTaskStatus(w, r)
	case "comments":
		return addTaskComment(w, r)
	case "checklist":
		return addChecklistItem(w, r)
	case "attachments":
		return uploadTaskAttachment(w, r)
	}
	http.NotFound(w, r)
	return nil
}

// taskFilters are the optional list filters shared by the list and count query.
type taskFilters struct {
	ProjectID  pgtype.UUID
	Status     *string
	AssigneeID pgtype.UUID
	LabelID    pgtype.UUID
	Search     *string
	DueFrom    pgtype.Timestamptz
	DueTo      pgtype.Timestamptz
}

func taskFiltersFromQuery(r *http.Request, currentUserId uuid.UUID) taskFilters {
	filters := taskFilters{}
	query := r.URL.Query()

	if id, err := uuid.Parse(query.Get("project_id")); err == nil {
		filters.ProjectID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if raw := query.Get("status"); raw != "" {
		if status, ok := taskservice.NormalizeTaskStatus(raw); ok {
			filters.Status = &status
		}
	}
	assignee := query.Get("assignee_id")
	if assignee == "me" {
		filters.AssigneeID = pgtype.UUID{Bytes: currentUserId, Valid: true}
	} else if id, err := uuid.Parse(assignee); err == nil {
		filters.AssigneeID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if id, err := uuid.Parse(query.Get("label_id")); err == nil {
		filters.LabelID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if search := strings.TrimSpace(query.Get("search")); search != "" {
		filters.Search = &search
	}
	if dueFrom, err := parseTaskDate(query.Get("due_from"), false); err == nil {
		filters.DueFrom = dueFrom
	}
	if dueTo, err := parseTaskDate(query.Get("due_to"), true); err == nil {
		filters.DueTo = dueTo
	}
	return filters
}

// parseTaskDate accepts RFC3339 or YYYY-MM-DD. A date-only upper bound covers
// the whole day instead of stopping at midnight.
func parseTaskDate(raw string, isUpperBound bool) (pgtype.Timestamptz, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return pgtype.Timestamptz{}, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return pgtype.Timestamptz{Time: parsed, Valid: true}, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return pgtype.Timestamptz{}, errors.New("invalid date")
	}
	if isUpperBound {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return pgtype.Timestamptz{Time: parsed, Valid: true}, nil
}
