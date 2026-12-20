package notifications

import (
	"context"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/mailer"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const emailDigestInterval = 30 * time.Second

// StartEmailDigestWorker batches emails; batching is the digest throttle, a 30s tick keeps delivery within a minute.
func StartEmailDigestWorker() {
	if env.Env.MailerEmail == "" {
		return
	}

	go func() {
		ticker := time.NewTicker(emailDigestInterval)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := dbx.GetPostgresDB()
			if err != nil {
				continue
			}
			FlushPendingEmails(context.Background(), pgConn)
		}
	}()
}

// FlushPendingEmails sends one digest per user/workspace; SKIP LOCKED prevents double sends, failures stay queued.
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
			Link:  env.Env.FrontendUrl + notification.Link,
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

	// the outbox owns delivery and retries; sending inline here would duplicate on a failed commit
	if err := mailer.Enqueue(ctx, queries, mailer.NotificationDigestToUser(user.Locale, user.Email, user.Name, workspace.Name, items)); err != nil {
		return
	}
	if err := queries.MarkNotificationsEmailed(ctx, ids); err != nil {
		return
	}
	_ = tx.Commit(ctx)
}
