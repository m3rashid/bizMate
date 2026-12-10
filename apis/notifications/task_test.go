package notifications

import (
	"testing"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

func TestTaskReminderKind(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if kind := taskReminderKind(now, now.Add(time.Hour)); kind != "due_soon" {
		t.Fatalf("kind = %q, want due_soon", kind)
	}
	if kind := taskReminderKind(now, now.Add(-time.Minute)); kind != "overdue" {
		t.Fatalf("kind = %q, want overdue", kind)
	}
}

func TestTaskRecipientsDeduplicatesAndExcludesTheActor(t *testing.T) {
	creator := uuid.New()
	first := uuid.New()
	second := uuid.New()
	task := repository.Task{CreatedByID: creator}

	recipients := taskRecipients(task, []uuid.UUID{first, first, second}, first)
	if len(recipients) != 2 || recipients[0] != second || recipients[1] != creator {
		t.Fatalf("recipients = %v, want [%s %s]", recipients, second, creator)
	}
}
