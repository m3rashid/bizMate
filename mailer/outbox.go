package mailer

import (
	"context"
	"errors"
	"log"
	"time"

	"bizMate/repository"
	"bizMate/utils"
)

const (
	outboxBatchSize   = 50
	outboxPollEvery   = 2 * time.Second
	outboxMaxAttempts = 5
	outboxRetryBase   = time.Minute
)

// Enqueue stores the mail in the outbox instead of sending it inline, so the
// request does not wait on SES and a failed send is retried instead of lost.
func Enqueue(ctx context.Context, queries *repository.Queries, mail Mail) error {
	if utils.Env.MailerEmail == "" {
		return errors.New("MAILER_EMAIL is not configured, skipping email")
	}
	if len(mail.To) == 0 {
		return errors.New("mail has no recipient")
	}
	id, err := utils.GenerateUuidV7()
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

// StartOutboxWorker sends queued mail on a tick. Rows are claimed with
// FOR UPDATE SKIP LOCKED, so every API instance can run this worker safely.
func StartOutboxWorker() {
	if utils.Env.MailerEmail == "" {
		return
	}

	go func() {
		ticker := time.NewTicker(outboxPollEvery)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := utils.GetPostgresDB()
			if err != nil {
				continue
			}
			FlushEmailOutbox(context.Background(), repository.New(pgConn))
		}
	}()
}

// FlushEmailOutbox sends due queued emails and reschedules failures with
// exponential backoff until outboxMaxAttempts.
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
		// the mail is out: a failed mark would re-send it after the lease, so
		// retry the bookkeeping before giving up on it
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
