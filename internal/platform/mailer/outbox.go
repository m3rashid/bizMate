package mailer

import (
	"context"
	"errors"
	"log"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"
)

const (
	outboxBatchSize   = 50
	outboxPollEvery   = 2 * time.Second
	outboxMaxAttempts = 5
	outboxRetryBase   = time.Minute
)

// Enqueue stores mail in the outbox instead of sending inline, so requests don't wait on SES and failures retry.
func Enqueue(ctx context.Context, queries *repository.Queries, mail Mail) error {
	if env.Env.MailerEmail == "" {
		return errors.New("MAILER_EMAIL is not configured, skipping email")
	}
	if len(mail.To) == 0 {
		return errors.New("mail has no recipient")
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return err
	}
	_, err = queries.EnqueueEmail(ctx, repository.EnqueueEmailParams{
		ID:        id,
		ToAddress: mail.To[0],
		Subject:   mail.Subject,
		BodyText:  mail.BodyText,
		BodyHtml:  mail.BodyHtml,
	})
	return err
}

// StartOutboxWorker sends queued mail on a tick; FOR UPDATE SKIP LOCKED lets every API instance run it safely.
func StartOutboxWorker() {
	if env.Env.MailerEmail == "" {
		return
	}

	go func() {
		ticker := time.NewTicker(outboxPollEvery)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := dbx.GetPostgresDB()
			if err != nil {
				continue
			}
			FlushEmailOutbox(context.Background(), repository.New(pgConn))
		}
	}()
}

// FlushEmailOutbox sends due queued emails and reschedules failures with exponential backoff until outboxMaxAttempts.
func FlushEmailOutbox(ctx context.Context, queries *repository.Queries) {
	emails, err := queries.ClaimDueEmails(ctx, outboxBatchSize)
	if err != nil {
		return
	}

	for _, email := range emails {
		mail := Mail{
			To:       []string{email.ToAddress},
			Subject:  email.Subject,
			BodyText: email.BodyText,
			BodyHtml: email.BodyHtml,
		}
		if err := mail.Send(); err != nil {
			msg := err.Error()
			delay := int32(outboxRetryBase.Seconds()) << min(email.Attempts-1, 5)
			_ = queries.RescheduleEmail(ctx, repository.RescheduleEmailParams{
				ID:           email.ID,
				LastError:    &msg,
				MaxAttempts:  outboxMaxAttempts,
				DelaySeconds: delay,
			})
			continue
		}
		// the mail is out: a failed mark would re-send it after the lease, so retry the bookkeeping
		var markErr error
		for attempt := 0; attempt < 3; attempt++ {
			if markErr = queries.MarkEmailSent(ctx, email.ID); markErr == nil {
				break
			}
		}
		if markErr != nil {
			log.Printf("mailer: email %s was sent but could not be marked: %v", email.ID, markErr)
		}
	}
}
