package notifications

import (
	"context"
	"time"

	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

const emailDigestInterval = 30 * time.Second

// StartEmailDigestWorker sends queued notification emails in batches. Batching
// is the digest throttle; a 30s tick keeps delivery within a minute.
func StartEmailDigestWorker() {
	if utils.Env.MailerEmail == "" {
		return
	}

	go func() {
		ticker := time.NewTicker(emailDigestInterval)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := utils.GetPostgresDB()
			if err != nil {
				continue
			}
			FlushPendingEmails(context.Background(), repository.New(pgConn))
		}
	}()
}

// FlushPendingEmails sends one digest email per user and workspace, then marks
// the included notifications emailed. Failed sends stay queued for the next tick.
func FlushPendingEmails(ctx context.Context, queries *repository.Queries) {
	recipients, err := queries.ListUsersWithPendingEmailNotifications(ctx)
	if err != nil {
		return
	}

	for _, recipient := range recipients {
		pending, err := queries.GetPendingEmailNotificationsForUser(ctx, repository.GetPendingEmailNotificationsForUserParams{
			UserID:      recipient.UserID,
			WorkspaceID: recipient.WorkspaceID,
		})
		if err != nil || len(pending) == 0 {
			continue
		}

		user, err := queries.GetUserById(ctx, recipient.UserID)
		if err != nil {
			continue
		}

		items := make([]mailer.NotificationDigestItem, 0, len(pending))
		ids := make([]uuid.UUID, 0, len(pending))
		for _, notification := range pending {
			items = append(items, mailer.NotificationDigestItem{
				Title: notification.Title,
				Link:  utils.Env.FrontendUrl + notification.Link,
			})
			ids = append(ids, notification.ID)
		}

		// a member removed after the notification was queued is discarded, not emailed
		member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
			UserID:      recipient.UserID,
			WorkspaceID: recipient.WorkspaceID,
		})
		if err != nil {
			continue
		}
		if !member {
			_ = queries.MarkNotificationsEmailed(ctx, ids)
			continue
		}

		workspace, err := queries.GetWorkspaceById(ctx, recipient.WorkspaceID)
		if err != nil {
			continue
		}

		if err := mailer.NotificationDigestToUser(user.Locale, user.Email, user.Name, workspace.Name, items).Send(); err != nil {
			continue
		}
		_ = queries.MarkNotificationsEmailed(ctx, ids)
	}
}
