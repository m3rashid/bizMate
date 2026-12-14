package notifications

import (
	"testing"

	"bizMate/repository"

	"github.com/google/uuid"
)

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
