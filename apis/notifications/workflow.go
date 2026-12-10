package notifications

import (
	"context"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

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
		inApp, email := resolveNotificationDelivery(stored, WorkflowCategory)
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
			Link:         link,
			EntityID:     pgtype.UUID{Bytes: entityID, Valid: entityID != uuid.Nil},
			InApp:        inApp,
			PendingEmail: email,
		}); err != nil {
			continue
		}
	}
}
