package workflow

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/shared"
	notificationservice "bizMate/internal/services/notifications"
	permissionservice "bizMate/internal/services/permissions"
	"bizMate/internal/services/taskcore"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *runContext) perform(action model.WorkflowAction) (map[string]interface{}, error) {
	switch action.Type {
	case ActionNotify:
		return r.notify(action.Config)
	case ActionCreateTask:
		return r.createTask(action.Config)
	case ActionCreateEvent:
		return r.createEvent(action.Config)
	case ActionAssignRole:
		return r.assignRole(action.Config)
	case ActionAssignPermission:
		return r.assignPermission(action.Config)
	case ActionWebhook:
		return r.sendWebhook(action.Config)
	}
	return nil, fmt.Errorf("unknown action %q", action.Type)
}

// require refuses an action the workflow builder could not perform themselves.
func (r *runContext) require(objectType repository.ObjectType, level repository.PermissionLevel) error {
	if permissionservice.Allows(r.held, objectType, level) {
		return nil
	}
	return fmt.Errorf("workflow owner does not have permission to %s %s", permissionLevelName(level), objectType)
}

func (r *runContext) notify(config map[string]interface{}) (map[string]interface{}, error) {
	recipients := []uuid.UUID{}
	for _, raw := range configStrings(config, "user_ids") {
		if id, err := uuid.Parse(raw); err == nil {
			recipients = append(recipients, id)
		}
	}
	if len(recipients) == 0 {
		recipients = append(recipients, r.workflow.CreatedByID)
	}

	title := RenderTemplate(configString(config, "title"), r.payload)
	if strings.TrimSpace(title) == "" {
		title = r.workflow.Name
	}
	body := RenderTemplate(configString(config, "body"), r.payload)
	link := RenderTemplate(configString(config, "link"), r.payload)
	if link == "" {
		link = fmt.Sprintf("/app/%s/workflows", r.workflow.WorkspaceID)
	}

	notificationservice.NotifyWorkflowAction(r.ctx, r.queries, r.workflow.WorkspaceID, recipients, title, body, link, r.workflow.ID)
	return map[string]interface{}{"notified": len(recipients)}, nil
}

func (r *runContext) createTask(config map[string]interface{}) (map[string]interface{}, error) {
	if err := r.require(repository.TaskObjectType, repository.PermissionLevelCreate); err != nil {
		return nil, err
	}

	title := RenderTemplate(configString(config, "title"), r.payload)
	if strings.TrimSpace(title) == "" {
		return nil, errors.New("task title is required")
	}
	priority := int16(configInt(config, "priority", 0))
	if priority < 0 {
		priority = 0
	}
	if priority > 4 {
		priority = 4
	}

	var dueDate *time.Time
	if days := configInt(config, "due_in_days", 0); days > 0 {
		due := now().AddDate(0, 0, days)
		dueDate = &due
	}
	var projectID *uuid.UUID
	if id, err := uuid.Parse(configString(config, "project_id")); err == nil {
		projectID = &id
	}
	assignees := []uuid.UUID{}
	for _, raw := range configStrings(config, "assignee_ids") {
		if userID, err := uuid.Parse(raw); err == nil {
			assignees = append(assignees, userID)
		}
	}

	sourceID := r.workflow.ID.String()
	created, err := taskcore.Create(r.ctx, permissionservice.Actor{
		UserID:      r.workflow.CreatedByID,
		WorkspaceID: r.workflow.WorkspaceID,
	}, taskcore.CreateInput{
		Title:       title,
		Description: RenderTemplate(configString(config, "description"), r.payload),
		Status:      configString(config, "status"),
		Priority:    priority,
		DueDate:     dueDate,
		ProjectID:   projectID,
		Assignees:   assignees,
		SourceType:  "workflow",
		SourceID:    &sourceID,
	})
	if err != nil {
		return nil, err
	}

	assigned := make([]string, 0, len(assignees))
	for _, userID := range assignees {
		assigned = append(assigned, userID.String())
	}
	return map[string]interface{}{"task_id": created.ID.String(), "title": created.Title, "assignees": assigned}, nil
}

func (r *runContext) createEvent(config map[string]interface{}) (map[string]interface{}, error) {
	if err := r.require(repository.CalendarEventObjectType, repository.PermissionLevelCreate); err != nil {
		return nil, err
	}

	name := RenderTemplate(configString(config, "name"), r.payload)
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("event name is required")
	}
	startRaw := strings.TrimSpace(RenderTemplate(configString(config, "start_time"), r.payload))
	if startRaw == "" {
		return nil, errors.New("event start time is required")
	}
	start, err := parseEventStart(startRaw, eventLocation(config))
	if err != nil {
		return nil, fmt.Errorf("could not understand event start time %q: %w", startRaw, err)
	}
	duration := configInt(config, "duration_minutes", 30)
	if duration < 5 {
		duration = 5
	}
	end := start.Add(time.Duration(duration) * time.Minute)

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	description := RenderTemplate(configString(config, "description"), r.payload)
	isPrivate := false
	if err := r.queries.CreateCalendarEvent(r.ctx, repository.CreateCalendarEventParams{
		WorkspaceID:     r.workflow.WorkspaceID,
		ID:              id,
		Name:            name,
		Description:     &description,
		StartTime:       pgtype.Timestamptz{Time: start, Valid: true},
		EndTime:         pgtype.Timestamptz{Time: end, Valid: true},
		IsPrivate:       &isPrivate,
		CreatedByID:     r.workflow.CreatedByID,
		IsAllDay:        false,
		ReminderMinutes: 0,
	}); err != nil {
		return nil, err
	}

	for _, raw := range configStrings(config, "attendee_ids") {
		userID, err := uuid.Parse(raw)
		if err != nil {
			continue
		}
		member, err := r.queries.IsUserWorkspaceMember(r.ctx, repository.IsUserWorkspaceMemberParams{UserID: userID, WorkspaceID: r.workflow.WorkspaceID})
		if err != nil || !member {
			continue
		}
		_ = r.queries.AddCalendarEventParticipant(r.ctx, repository.AddCalendarEventParticipantParams{
			UserID: userID, EventID: id,
		})
	}
	return map[string]interface{}{"event_id": id.String(), "name": name, "start_time": start.Format(time.RFC3339)}, nil
}

func (r *runContext) assignRole(config map[string]interface{}) (map[string]interface{}, error) {
	userID, err := uuid.Parse(configString(config, "user_id"))
	if err != nil {
		return nil, errors.New("assign_role needs a valid user_id")
	}

	var role repository.Role
	if roleName := configString(config, "role_name"); roleName != "" {
		role, err = r.queries.GetRoleByName(r.ctx, repository.GetRoleByNameParams{WorkspaceID: r.workflow.WorkspaceID, Name: roleName})
		if err != nil {
			return nil, fmt.Errorf("unknown role")
		}
	} else {
		roleID, parseErr := uuid.Parse(configString(config, "role_id"))
		if parseErr != nil {
			return nil, errors.New("assign_role needs a valid role_id or role_name")
		}
		role, err = r.queries.GetRoleById(r.ctx, repository.GetRoleByIdParams{ID: roleID, WorkspaceID: r.workflow.WorkspaceID})
		if err != nil {
			return nil, fmt.Errorf("unknown role")
		}
	}

	if !permissionservice.CanGrantPermissions(r.held, role.Permissions) {
		return nil, errors.New("workflow owner cannot grant this role")
	}
	rows, err := r.queries.AddUserToRole(r.ctx, repository.AddUserToRoleParams{
		RoleID: role.ID, UserID: userID, WorkspaceID: r.workflow.WorkspaceID,
	})
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, errors.New("user and role must belong to this workspace")
	}
	// every grant path must drop the permission cache, or the next check serves the pre-grant set for up to 15s
	permissionservice.InvalidateUserPermissions(userID, r.workflow.WorkspaceID)
	return map[string]interface{}{"user_id": userID.String(), "role_id": role.ID.String()}, nil
}

func (r *runContext) assignPermission(config map[string]interface{}) (map[string]interface{}, error) {
	userID, err := uuid.Parse(configString(config, "user_id"))
	if err != nil {
		return nil, errors.New("assign_permission needs a valid user_id")
	}
	objectType := repository.ObjectType(configString(config, "object_type"))
	if objectType == "" {
		return nil, errors.New("assign_permission needs an object_type")
	}
	level := repository.PermissionLevel(configInt(config, "level", 0))
	if level <= 0 || level&^repository.PermissionLevelAll != 0 {
		return nil, errors.New("invalid permission level")
	}
	requested := repository.RolePermissions{{ObjectType: objectType, Level: level}}
	if !permissionservice.CanGrantPermissions(r.held, requested) {
		return nil, errors.New("workflow owner cannot grant this permission")
	}
	member, err := r.queries.IsUserWorkspaceMember(r.ctx, repository.IsUserWorkspaceMemberParams{
		UserID: userID, WorkspaceID: r.workflow.WorkspaceID,
	})
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, errors.New("user is not a member of this workspace")
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	if err := r.queries.AddBarePermissionToUser(r.ctx, repository.AddBarePermissionToUserParams{
		ID:          id,
		UserID:      userID,
		WorkspaceID: r.workflow.WorkspaceID,
		ObjectType:  objectType,
		ObjectID:    uuid.Nil,
		Level:       level,
	}); err != nil {
		return nil, err
	}
	// every grant path must drop the permission cache, or the next check serves the pre-grant set for up to 15s
	permissionservice.InvalidateUserPermissions(userID, r.workflow.WorkspaceID)
	return map[string]interface{}{"user_id": userID.String(), "object_type": string(objectType), "level": int32(level)}, nil
}

func permissionLevelName(level repository.PermissionLevel) string {
	switch level {
	case repository.PermissionLevelRead:
		return "read"
	case repository.PermissionLevelCreate:
		return "create"
	case repository.PermissionLevelUpdate:
		return "update"
	case repository.PermissionLevelDelete:
		return "delete"
	case repository.PermissionLevelExport:
		return "export"
	case repository.PermissionLevelAdmin:
		return "admin"
	}
	return "access"
}

// eventLocation is the zone for offset-less start times, like the schedule trigger; bad names use UTC.
func eventLocation(config map[string]interface{}) *time.Location {
	if tz := configString(config, "timezone"); tz != "" {
		if location, err := time.LoadLocation(tz); err == nil {
			return location
		}
	}
	return time.UTC
}

// parseEventStart accepts RFC3339, naive date-time or bare date (09:00); naive values are wall-clock in location.
func parseEventStart(raw string, location *time.Location) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed, nil
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if parsed, err := time.ParseInLocation(layout, raw, location); err == nil {
			return parsed, nil
		}
	}
	if parsed, err := time.ParseInLocation("2006-01-02", raw, location); err == nil {
		return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 9, 0, 0, 0, location), nil
	}
	return time.Time{}, errors.New("expected a date like 2006-01-02, a time like 2006-01-02 15:04, or a timestamp with an offset")
}

func parsePgUUID(raw string) pgtype.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}
