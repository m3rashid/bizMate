package notifications

import (
	"context"
	"time"

	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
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
			FlushPendingEmails(context.Background(), pgConn)
		}
	}()
}

// FlushPendingEmails sends one digest email per user and workspace. Every
// recipient is handled in a transaction that locks its pending rows with SKIP
// LOCKED, so two API instances never send the same digest twice; a failed send
// rolls back and stays queued for the next tick.
func FlushPendingEmails(ctx context.Context, pool *pgxpool.Pool) {
	queries := repository.New(pool)
	recipients, err := queries.ListUsersWithPendingEmailNotifications(ctx)
	if err != nil {
		return
	}

	for _, recipient := range recipients {
		flushRecipient(ctx, pool, recipient.UserID, recipient.WorkspaceID)
	}
}

func flushRecipient(ctx context.Context, pool *pgxpool.Pool, userID, workspaceID uuid.UUID) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)

	queries := repository.New(tx)
	pending, err := queries.GetPendingEmailNotificationsForUserForUpdate(ctx, repository.GetPendingEmailNotificationsForUserForUpdateParams{
		UserID:      userID,
		WorkspaceID: workspaceID,
	})
	if err != nil || len(pending) == 0 {
		return
	}

	user, err := queries.GetUserById(ctx, userID)
	if err != nil {
		return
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
		UserID:      userID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return
	}
	if !member {
		if err := queries.MarkNotificationsEmailed(ctx, ids); err != nil {
			return
		}
		_ = tx.Commit(ctx)
		return
	}

	workspace, err := queries.GetWorkspaceById(ctx, workspaceID)
	if err != nil {
		return
	}

	if err := mailer.NotificationDigestToUser(user.Locale, user.Email, user.Name, workspace.Name, items).Send(); err != nil {
		return
	}
	if err := queries.MarkNotificationsEmailed(ctx, ids); err != nil {
		return
	}
	_ = tx.Commit(ctx)
}
