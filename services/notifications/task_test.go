package notifications

import (
	"testing"
	"time"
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
