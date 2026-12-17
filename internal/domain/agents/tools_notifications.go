package agents

import (
	"context"
	"encoding/json"
	"fmt"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	notificationservice "bizMate/internal/services/notifications"
)

// Notification tools work on the actor's own rows (their inbox, their preferences),
// so like the HTTP routes they need no object-level permission. Workspace read is the
// membership proxy the permission check understands.

func unreadNotificationsCountTool() Tool {
	return NewReadTool("notifications.unread_count", "Count your unread notifications in this workspace.",
		json.RawMessage(`{"type":"object","properties":{}}`),
		repository.WorkspaceObjectType,
		func(count int64) string { return fmt.Sprintf("%d unread notifications.", count) },
		func(ctx context.Context, env ToolEnv, _ struct{}) (int64, error) {
			return env.Queries.CountUnreadNotifications(ctx, repository.CountUnreadNotificationsParams{
				UserID: env.Actor.UserID, WorkspaceID: env.Actor.WorkspaceID,
			})
		})
}

type markNotificationReadInput struct {
	NotificationID string `json:"notification_id"`
}

func markNotificationReadTool() Tool {
	return NewQueriesTool("notifications.mark_read", func(ctx context.Context, env ToolEnv, in markNotificationReadInput) (map[string]string, error) {
		id, err := parseUuidArg(in.NotificationID)
		if err != nil {
			return nil, err
		}
		updated, err := env.Queries.MarkNotificationRead(ctx, repository.MarkNotificationReadParams{
			ID: id, UserID: env.Actor.UserID, WorkspaceID: env.Actor.WorkspaceID,
		})
		if err != nil {
			return nil, err
		}
		if updated == 0 {
			return nil, fmt.Errorf("%w: unknown notification", ErrInvalidInput)
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[markNotificationReadInput, map[string]string]{
		Description: "Mark one of your notifications as read.",
		Schema:      json.RawMessage(`{"type":"object","required":["notification_id"],"properties":{"notification_id":{"type":"string"}}}`),
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Marked notification " + out["id"] + " read" },
	})
}

func markAllNotificationsReadTool() Tool {
	return NewQueriesTool("notifications.mark_all_read", func(ctx context.Context, env ToolEnv, _ struct{}) (map[string]string, error) {
		if err := env.Queries.MarkAllNotificationsRead(ctx, repository.MarkAllNotificationsReadParams{
			UserID: env.Actor.UserID, WorkspaceID: env.Actor.WorkspaceID,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"status": "ok"}, nil
	}, ToolOptions[struct{}, map[string]string]{
		Description: "Mark all of your notifications in this workspace as read.",
		Schema:      json.RawMessage(`{"type":"object","properties":{}}`),
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(map[string]string) string { return "Marked all notifications read" },
	})
}

func notificationPreferencesTool() Tool {
	return NewReadTool("notifications.preferences", "List your notification delivery preferences per category.",
		json.RawMessage(`{"type":"object","properties":{}}`),
		repository.WorkspaceObjectType,
		func(preferences []contracts.NotificationPreference) string {
			return fmt.Sprintf("Preferences for %d categories.", len(preferences))
		},
		func(ctx context.Context, env ToolEnv, _ struct{}) ([]contracts.NotificationPreference, error) {
			stored, err := env.Queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
				UserID: env.Actor.UserID, WorkspaceID: env.Actor.WorkspaceID,
			})
			if err != nil {
				return nil, err
			}
			preferences := make([]contracts.NotificationPreference, 0, len(notificationservice.Categories))
			for _, category := range notificationservice.Categories {
				inApp, email := notificationservice.ResolveNotificationDelivery(stored, category)
				preferences = append(preferences, contracts.NotificationPreference{Category: category, InApp: inApp, Email: email})
			}
			return preferences, nil
		})
}

type updateNotificationPreferenceInput struct {
	Category string `json:"category"`
	InApp    *bool  `json:"in_app"`
	Email    *bool  `json:"email"`
}

func updateNotificationPreferenceTool() Tool {
	return NewQueriesTool("notifications.update_preference", func(ctx context.Context, env ToolEnv, in updateNotificationPreferenceInput) (map[string]string, error) {
		if in.InApp == nil || in.Email == nil || !notificationservice.IsCategory(in.Category) {
			return nil, ErrInvalidInput
		}
		if err := env.Queries.UpsertNotificationPreference(ctx, repository.UpsertNotificationPreferenceParams{
			UserID:      env.Actor.UserID,
			WorkspaceID: env.Actor.WorkspaceID,
			Category:    in.Category,
			InApp:       *in.InApp,
			Email:       *in.Email,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"category": in.Category}, nil
	}, ToolOptions[updateNotificationPreferenceInput, map[string]string]{
		Description: "Set in-app and email delivery for one notification category.",
		Schema:      json.RawMessage(`{"type":"object","required":["category","in_app","email"],"properties":{"category":{"type":"string"},"in_app":{"type":"boolean"},"email":{"type":"boolean"}}}`),
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated preference for " + out["category"] },
	})
}

// NotificationReadTools and NotificationWriteTools cover the inbox actions a human has.
func NotificationReadTools() []Tool {
	return []Tool{unreadNotificationsCountTool(), notificationPreferencesTool()}
}

func NotificationWriteTools() []Tool {
	return []Tool{markNotificationReadTool(), markAllNotificationsReadTool(), updateNotificationPreferenceTool()}
}
