package tasks

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/services/taskcore"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(
		mux,
		"GET "+initialRoute+"/all",
		httpx.Handler(paginateTasks),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/one/{taskId}",
		httpx.Handler(getTask),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/labels/all",
		httpx.Handler(listTaskLabels),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/meta/members",
		httpx.Handler(listTaskMemberOptions),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/views/all",
		httpx.Handler(listSavedViews),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/views/create",
		httpx.Handler(createSavedView),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/views/delete",
		httpx.Handler(deleteSavedView),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/bulk",
		httpx.Handler(bulkUpdateTasks),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/bulk-delete",
		httpx.Handler(bulkDeleteTasks),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/export",
		httpx.Handler(exportTasks),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelExport),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/import",
		httpx.Handler(importTasks),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/create",
		httpx.Handler(createTask),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/update",
		httpx.Handler(updateTask),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/delete/{taskId}",
		httpx.Handler(deleteTask),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/labels/create",
		httpx.Handler(createTaskLabel),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/labels/delete",
		httpx.Handler(deleteTaskLabel),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	// status, comments, checklist and attachments share one pattern: separate registration would conflict with /delete/{taskId}
	httpx.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/{action}",
		httpx.Handler(taskAction),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/{taskId}/attachments/{attachmentId}/download",
		httpx.Handler(downloadTaskAttachment),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/{taskId}/attachments/{attachmentId}/thumbnail",
		httpx.Handler(downloadTaskAttachmentThumbnail),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/comments/{commentId}/delete",
		httpx.Handler(deleteTaskComment),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/checklist/{itemId}/update",
		httpx.Handler(updateChecklistItem),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/checklist/{itemId}/delete",
		httpx.Handler(deleteChecklistItem),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/attachments/upload-url",
		httpx.Handler(createTaskAttachmentUploadUrl),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.TaskObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{taskId}/attachments/{attachmentId}/delete",
		httpx.Handler(deleteTaskAttachmentHandler),
		authn.CheckAuthWithWorkspace,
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
		if status, ok := taskcore.NormalizeTaskStatus(raw); ok {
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

// parseTaskDate accepts RFC3339 or YYYY-MM-DD; a date-only upper bound covers the whole day, not just midnight.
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
