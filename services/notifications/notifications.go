// Package notifications holds notification delivery shared by HTTP handlers and
// background workers. It must not import fiber: the workflow worker links it.
package notifications

import (
	"context"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	WorkflowCategory = "workflow"
	AgentCategory    = "agent"
)

// ResolveNotificationDelivery applies the user's stored preference for a
// category; no preference means both channels are on.
func ResolveNotificationDelivery(stored []repository.NotificationPreference, category string) (inApp, email bool) {
	for _, pref := range stored {
		if pref.Category == category {
			return pref.InApp, pref.Email
		}
	}
	return true, true
}

// NotifyWorkflowAction creates one inbox row per recipient for a workflow
// action, honoring each user's notification preferences. Best-effort: a
// failure never fails the workflow run.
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
		safeLink := utils.SafeNotificationLink(link)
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

		id, err := utils.GenerateUuidV7()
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

// NotifyAgentUser creates one inbox row for a user about an agent event,
// honoring their notification preferences. Best-effort: a failure never fails
// the agent run.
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

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return
	}

	// a stored href is rendered in the inbox: never keep javascript:/data:
	safeLink := utils.SafeNotificationLink(link)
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
