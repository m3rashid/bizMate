package agents

import (
	"context"
	"fmt"
	"strings"

	"bizMate/internal/data/repository"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Calendar tools mirror the event routes' object rules: the actor must see the event,
// and may change it only as its creator or with workspace admin rights. Recurrence
// splitting and attendee/invite fan-out stay in the app for now.

func canManageCalendarEvent(ctx context.Context, env ToolEnv, creatorID uuid.UUID) bool {
	if creatorID == env.Actor.UserID {
		return true
	}
	held, err := permissionservice.GetUserPermissionsUncached(ctx, env.Queries, env.Actor.UserID, env.Actor.WorkspaceID)
	if err != nil {
		return false
	}
	return permissionservice.Allows(held, repository.WorkspaceObjectType, repository.PermissionLevelAdmin)
}

func loadManageableEvent(ctx context.Context, env ToolEnv, raw string) (repository.GetCalendarEventMetaRow, error) {
	id, err := parseUuidArg(raw)
	if err != nil {
		return repository.GetCalendarEventMetaRow{}, err
	}
	meta, err := env.Queries.GetCalendarEventMeta(ctx, repository.GetCalendarEventMetaParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
	if err != nil {
		return repository.GetCalendarEventMetaRow{}, err
	}
	if !canManageCalendarEvent(ctx, env, meta.CreatedByID) {
		return repository.GetCalendarEventMetaRow{}, fmt.Errorf("%w: you cannot edit this event", ErrInvalidInput)
	}
	if meta.RecurrenceRule != nil && *meta.RecurrenceRule != "" {
		return repository.GetCalendarEventMetaRow{}, fmt.Errorf("%w: recurring events must be edited in the app", ErrInvalidInput)
	}
	return meta, nil
}

func parseRequiredTime(raw string) (pgtype.Timestamptz, error) {
	if strings.TrimSpace(raw) == "" {
		return pgtype.Timestamptz{}, ErrInvalidInput
	}
	return parseOptionalTime(raw)
}

type getCalendarEventInput struct {
	ID string `json:"id"`
}

func getCalendarEventTool() Tool {
	return NewReadTool("events.get", "Get one calendar event by id, if it is visible to you.",
		repository.CalendarEventObjectType,
		func(event repository.CalendarEvent) string { return "Event " + event.Name },
		func(ctx context.Context, env ToolEnv, in getCalendarEventInput) (repository.CalendarEvent, error) {
			id, err := parseUuidArg(in.ID)
			if err != nil {
				return repository.CalendarEvent{}, err
			}
			return env.Queries.GetCalendarEventById(ctx, repository.GetCalendarEventByIdParams{
				ID: id, WorkspaceID: env.Actor.WorkspaceID, UserID: env.Actor.UserID,
			})
		})
}

type updateCalendarEventInput struct {
	EventID         string `json:"event_id"`
	Name            string `json:"name"`
	StartTime       string `json:"start_time" desc:"RFC3339"`
	EndTime         string `json:"end_time" desc:"RFC3339"`
	Description     string `json:"description" optional:"true"`
	Location        string `json:"location" optional:"true"`
	IsAllDay        bool   `json:"is_all_day" optional:"true"`
	IsPrivate       *bool  `json:"is_private"`
	Color           string `json:"color" optional:"true"`
	ReminderMinutes int32  `json:"reminder_minutes" optional:"true"`
}

func updateCalendarEventTool() Tool {
	return NewQueriesTool("events.update", func(ctx context.Context, env ToolEnv, in updateCalendarEventInput) (map[string]string, error) {
		meta, err := loadManageableEvent(ctx, env, in.EventID)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSpace(in.Name)
		if name == "" || len(name) > 200 {
			return nil, ErrInvalidInput
		}
		start, err := parseRequiredTime(in.StartTime)
		if err != nil {
			return nil, err
		}
		end, err := parseRequiredTime(in.EndTime)
		if err != nil || !end.Time.After(start.Time) {
			return nil, ErrInvalidInput
		}
		if err := env.Queries.UpdateCalendarEvent(ctx, repository.UpdateCalendarEventParams{
			ID:              meta.ID,
			WorkspaceID:     meta.WorkspaceID,
			Name:            name,
			Description:     optionalString(in.Description),
			StartTime:       start,
			EndTime:         end,
			IsPrivate:       in.IsPrivate,
			Location:        optionalString(in.Location),
			IsAllDay:        in.IsAllDay,
			Color:           optionalString(in.Color),
			ReminderMinutes: in.ReminderMinutes,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": meta.ID.String()}, nil
	}, ToolOptions[updateCalendarEventInput, map[string]string]{
		Description: "Update a non-recurring calendar event you created (or any event as a workspace admin).",
		ObjectType:  repository.CalendarEventObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated event " + out["id"] },
		Link:        func(_ updateCalendarEventInput, _ map[string]string) string { return "/calendar" },
	})
}

func deleteCalendarEventTool() Tool {
	return NewQueriesTool("events.delete", func(ctx context.Context, env ToolEnv, in getCalendarEventInput) (map[string]string, error) {
		meta, err := loadManageableEvent(ctx, env, in.ID)
		if err != nil {
			return nil, err
		}
		if err := env.Queries.DeleteCalendarEvent(ctx, repository.DeleteCalendarEventParams{ID: meta.ID, WorkspaceID: meta.WorkspaceID}); err != nil {
			return nil, err
		}
		return map[string]string{"id": meta.ID.String()}, nil
	}, ToolOptions[getCalendarEventInput, map[string]string]{
		Description: "Delete a non-recurring calendar event you created (or any event as a workspace admin). Requires approval.",
		ObjectType:  repository.CalendarEventObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Deleted event " + out["id"] },
	})
}

// CalendarExtraTools are the calendar capabilities beyond list and create.
func CalendarExtraTools() []Tool {
	return []Tool{
		getCalendarEventTool(),
		updateCalendarEventTool(),
		deleteCalendarEventTool(),
	}
}
