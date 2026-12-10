package calendar

import (
	"testing"
	"time"
)

func TestCalendarReminderDue(t *testing.T) {
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)

	if !calendarReminderDue(now, now.Add(10*time.Minute), 10) {
		t.Fatal("a 10 minute reminder must fire when the event starts in 10 minutes")
	}
	if calendarReminderDue(now, now.Add(10*time.Minute), 0) {
		t.Fatal("an event without a reminder must not fire")
	}
	if calendarReminderDue(now, now.Add(4*time.Hour), 60) {
		t.Fatal("a reminder more than one tick away must wait")
	}
	if calendarReminderDue(now, now.Add(-time.Hour), 10) {
		t.Fatal("a reminder older than one tick is skipped")
	}
	// an all-day event a day ahead with a one-day reminder
	if !calendarReminderDue(now, now.Add(24*time.Hour), 24*60) {
		t.Fatal("a one day reminder must fire a day before")
	}
}
