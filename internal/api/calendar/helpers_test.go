package calendar

import (
	"bizMate/internal/data/repository"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/teambition/rrule-go"
)

func tsAt(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func TestExpandCalendarEvents(t *testing.T) {
	rule := "FREQ=DAILY"
	oneOff := repository.CalendarEvent{
		ID:             [16]byte{1},
		Name:           "one-off",
		StartTime:      tsAt(time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)),
		EndTime:        tsAt(time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)),
		RecurrenceRule: nil,
	}
	master := repository.CalendarEvent{
		ID:             [16]byte{2},
		Name:           "daily standup",
		StartTime:      tsAt(time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)),
		EndTime:        tsAt(time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)),
		RecurrenceRule: &rule,
	}

	windowStart := tsAt(time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC))
	windowEnd := tsAt(time.Date(2026, 3, 4, 23, 59, 59, 0, time.UTC))

	events := expandCalendarEvents([]repository.CalendarEvent{oneOff, master}, nil, windowStart, windowEnd)

	if len(events) != 4 { // the one-off + three daily occurrences (2nd, 3rd, 4th)
		t.Fatalf("expected 4 expanded events, got %d", len(events))
	}

	occurrences := 0
	for _, event := range events {
		if event.Name != "daily standup" {
			continue
		}
		occurrences++
		if event.ID != master.ID {
			t.Fatal("occurrences must keep the master id (editing acts on the series)")
		}
		wantStart := time.Date(2026, 3, 1+occurrences, 9, 0, 0, 0, time.UTC)
		if !event.StartTime.Time.Equal(wantStart) {
			t.Fatalf("occurrence %d starts at %v, want %v", occurrences, event.StartTime.Time, wantStart)
		}
		if got := event.EndTime.Time.Sub(event.StartTime.Time); got != 30*time.Minute {
			t.Fatalf("occurrence duration must be preserved, got %v", got)
		}
	}
	if occurrences != 3 {
		t.Fatalf("expected 3 occurrences of the recurring master, got %d", occurrences)
	}

	// a malformed rule must degrade to the single stored occurrence, not fail the calendar
	badRule := "FREQ=NOT-A-FREQUENCY"
	broken := master
	broken.RecurrenceRule = &badRule
	events = expandCalendarEvents([]repository.CalendarEvent{broken}, nil, windowStart, windowEnd)
	if len(events) != 1 {
		t.Fatalf("malformed rule should fall back to one event, got %d", len(events))
	}
}

func TestExpandCalendarEventsCapsPathologicalRules(t *testing.T) {
	// a SECONDLY rule over a month would otherwise materialize ~2.6M rows
	secondly := "FREQ=SECONDLY"
	bomb := repository.CalendarEvent{
		ID:             [16]byte{3},
		Name:           "bomb",
		StartTime:      tsAt(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)),
		EndTime:        tsAt(time.Date(2026, 3, 1, 0, 0, 1, 0, time.UTC)),
		RecurrenceRule: &secondly,
	}

	windowStart := tsAt(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	windowEnd := tsAt(time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC))

	events := expandCalendarEvents([]repository.CalendarEvent{bomb}, nil, windowStart, windowEnd)
	if len(events) != maxRecurrenceRowsPerEvent {
		t.Fatalf("SECONDLY rule must be capped at %d rows, got %d", maxRecurrenceRowsPerEvent, len(events))
	}
}

func TestRruleStringParses(t *testing.T) {
	// guards the exact string format the frontend selector emits
	for _, s := range []string{"FREQ=DAILY", "FREQ=WEEKLY", "FREQ=MONTHLY"} {
		if _, err := rrule.StrToRRule(s); err != nil {
			t.Fatalf("rule %q must parse: %v", s, err)
		}
	}
}

func TestGetWeekStartAndEndUsesSundayWeeksAcrossYearBoundary(t *testing.T) {
	start, end := getWeekStartAndEnd(2026, 1)
	if want := time.Date(2025, time.December, 28, 0, 0, 0, 0, time.UTC); !start.Time.Equal(want) {
		t.Fatalf("week 1 starts %v, want %v", start.Time, want)
	}
	if want := time.Date(2026, time.January, 3, 23, 59, 59, 999999999, time.UTC); !end.Time.Equal(want) {
		t.Fatalf("week 1 ends %v, want %v", end.Time, want)
	}
}

func TestParseRequestedCalendarRange(t *testing.T) {
	if _, _, ok, err := parseRequestedCalendarRange("", ""); err != nil || ok {
		t.Fatalf("empty range = %v, %v; want no range and no error", ok, err)
	}
	start, end, ok, err := parseRequestedCalendarRange("2026-12-09T18:30:00Z", "2026-12-10T18:29:59Z")
	if err != nil || !ok || end.Sub(start) != 24*time.Hour-1*time.Second {
		t.Fatalf("valid range = %v %v %v %v", start, end, ok, err)
	}
	if _, _, _, err := parseRequestedCalendarRange("2026-12-10T00:00:00Z", "2026-12-09T00:00:00Z"); err == nil {
		t.Fatal("an inverted range must be rejected")
	}
	if _, _, _, err := parseRequestedCalendarRange("2026-01-01T00:00:00Z", "2026-03-01T00:00:00Z"); err == nil {
		t.Fatal("a range beyond the maximum must be rejected")
	}
	if _, _, _, err := parseRequestedCalendarRange("not-a-date", "2026-12-10T00:00:00Z"); err == nil {
		t.Fatal("garbage must be rejected")
	}
}

func TestCalendarParticipantIds(t *testing.T) {
	creator := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	attendee := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	ids := calendarParticipantIds(creator, []uuid.UUID{attendee, creator, uuid.Nil, attendee})
	if len(ids) != 2 || ids[0] != creator || ids[1] != attendee {
		t.Fatalf("participants = %v, want [creator attendee]", ids)
	}

	if ids := calendarParticipantIds(creator, nil); len(ids) != 1 || ids[0] != creator {
		t.Fatalf("creator must always be a participant, got %v", ids)
	}
}

func TestExpandCalendarEventsSkipsExceptions(t *testing.T) {
	rule := "FREQ=DAILY"
	master := repository.CalendarEvent{
		ID:             [16]byte{4},
		Name:           "daily",
		StartTime:      tsAt(time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)),
		EndTime:        tsAt(time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)),
		RecurrenceRule: &rule,
	}
	windowStart := tsAt(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	windowEnd := tsAt(time.Date(2026, 3, 3, 23, 59, 59, 0, time.UTC))

	skipped := map[uuid.UUID]map[int64]bool{
		master.ID: {time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC).UnixNano(): true},
	}
	events := expandCalendarEvents([]repository.CalendarEvent{master}, skipped, windowStart, windowEnd)
	if len(events) != 2 {
		t.Fatalf("expected 2 occurrences after skipping one, got %d", len(events))
	}
	for _, event := range events {
		if event.StartTime.Time.Equal(time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)) {
			t.Fatal("the skipped occurrence must not be returned")
		}
	}
}

func TestWithUntilClosesTheSeries(t *testing.T) {
	until := time.Date(2026, 3, 2, 8, 59, 59, 0, time.UTC)
	if got := withUntil("FREQ=WEEKLY;INTERVAL=2", until); got != "FREQ=WEEKLY;INTERVAL=2;UNTIL=20260302T085959Z" {
		t.Fatalf("withUntil = %q", got)
	}
	// an existing UNTIL is replaced, not duplicated
	if got := withUntil("FREQ=DAILY;UNTIL=20270101T000000Z", until); got != "FREQ=DAILY;UNTIL=20260302T085959Z" {
		t.Fatalf("withUntil must replace UNTIL, got %q", got)
	}
}
