// Package notifications is notification delivery shared by HTTP handlers and workers; it must not import fiber.
package notifications

import (
	"context"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	WorkflowCategory = "workflow"
	AgentCategory    = "agent"
)

// Categories is every notification category a user can configure.
var Categories = []string{FormResponseCategory, TaskAssignedCategory, TaskCommentCategory, TaskDueCategory, CalendarEventCategory, WorkflowCategory, AgentCategory}

// IsCategory reports whether category is one a user can configure.
func IsCategory(category string) bool {
	for _, known := range Categories {
		if known == category {
			return true
		}
	}
	return false
}

// ResolveNotificationDelivery applies stored preferences per category; no preference means both channels on.
func ResolveNotificationDelivery(stored []repository.NotificationPreference, category string) (inApp, email bool) {
	for _, pref := range stored {
		if pref.Category == category {
			return pref.InApp, pref.Email
		}
	}
	return true, true
}

// NotifyWorkflowAction creates an inbox row per recipient honoring preferences; best-effort, never fails the run.
func NotifyWorkflowAction(
	ctx context.Context,
	queries *repository.Queries,
	workspaceID uuid.UUID,
	userIDs []uuid.UUID,
	title string,
	body string,
	link string,
	entityID uuid.UUID,
) {
	seen := map[uuid.UUID]bool{}
	for _, userID := range userIDs {
		if userID == uuid.Nil || seen[userID] {
			continue
		}
		seen[userID] = true

		// a stored href is rendered in the inbox: never keep javascript:/data:
		safeLink := shared.SafeNotificationLink(link)
		if safeLink == "" {
			safeLink = "/app/" + workspaceID.String()
		}

		member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
			UserID:      userID,
			WorkspaceID: workspaceID,
		})
		if err != nil || !member {
			continue
		}

		stored, err := queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
			UserID:      userID,
			WorkspaceID: workspaceID,
		})
		if err != nil {
			continue
		}
		inApp, email := ResolveNotificationDelivery(stored, WorkflowCategory)
		if !inApp && !email {
			continue
		}

		id, err := shared.GenerateUuidV7()
		if err != nil {
			continue
		}

		if _, err := queries.CreateNotification(ctx, repository.CreateNotificationParams{
			ID:           id,
			WorkspaceID:  workspaceID,
			UserID:       userID,
			Category:     WorkflowCategory,
			Title:        title,
			Body:         body,
			Link:         safeLink,
			EntityID:     pgtype.UUID{Bytes: entityID, Valid: entityID != uuid.Nil},
			InApp:        inApp,
			PendingEmail: email,
		}); err != nil {
			continue
		}
	}
}

// NotifyAgentUser creates an inbox row about an agent event honoring preferences; best-effort, never fails the run.
func NotifyAgentUser(
	ctx context.Context,
	queries *repository.Queries,
	workspaceID uuid.UUID,
	userID uuid.UUID,
	title string,
	body string,
	link string,
	entityID uuid.UUID,
) {
	if userID == uuid.Nil {
		return
	}

	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      userID,
		WorkspaceID: workspaceID,
	})
	if err != nil || !member {
		return
	}

	stored, err := queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
		UserID:      userID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return
	}
	inApp, email := ResolveNotificationDelivery(stored, AgentCategory)
	if !inApp && !email {
		return
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return
	}

	// a stored href is rendered in the inbox: never keep javascript:/data:
	safeLink := shared.SafeNotificationLink(link)
	if safeLink == "" {
		safeLink = "/app/" + workspaceID.String()
	}

	_, _ = queries.CreateNotification(ctx, repository.CreateNotificationParams{
		ID:           id,
		WorkspaceID:  workspaceID,
		UserID:       userID,
		Category:     AgentCategory,
		Title:        title,
		Body:         body,
		Link:         safeLink,
		EntityID:     pgtype.UUID{Bytes: entityID, Valid: entityID != uuid.Nil},
		InApp:        inApp,
		PendingEmail: email,
	})
}
