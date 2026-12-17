package calendar

import (
	"strings"
	"testing"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"

	"github.com/google/uuid"
)

func TestICSExportImportRoundTrip(t *testing.T) {
	description := "Lunch; with, team\nSecond line"
	location := "Room 4"
	start := time.Date(2026, 3, 2, 9, 30, 0, 0, time.Local)
	end := start.Add(time.Hour)

	ics := buildICS([]repository.CalendarEvent{{
		ID:          uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Name:        "Standup, daily; sync",
		Description: &description,
		Location:    &location,
		StartTime:   tsAt(start),
		EndTime:     tsAt(end),
	}})

	if !strings.Contains(ics, "BEGIN:VEVENT") || !strings.Contains(ics, "END:VCALENDAR") {
		t.Fatalf("not an iCal document:\n%s", ics)
	}

	parsed := parseICS(ics)
	if len(parsed) != 1 {
		t.Fatalf("expected one event, got %d", len(parsed))
	}
	event := parsed[0]
	if event.Name != "Standup, daily; sync" {
		t.Fatalf("name = %q", event.Name)
	}
	if event.Description != description {
		t.Fatalf("description = %q, want %q", event.Description, description)
	}
	if event.Location != location {
		t.Fatalf("location = %q", event.Location)
	}
	if !event.StartTime.Time.Equal(start) || !event.EndTime.Time.Equal(end) {
		t.Fatalf("times = %v - %v, want %v - %v", event.StartTime.Time, event.EndTime.Time, start, end)
	}
	if event.AllDay {
		t.Fatal("a timed event must not become all-day")
	}
}

func TestICSAllDayRoundTrip(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 3, 2, 23, 59, 59, 0, time.Local)

	ics := buildICS([]repository.CalendarEvent{{
		ID:        uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		Name:      "Conference",
		StartTime: tsAt(start),
		EndTime:   tsAt(end),
		IsAllDay:  true,
	}})
	parsed := parseICS(ics)
	if len(parsed) != 1 || !parsed[0].AllDay {
		t.Fatalf("expected one all-day event, got %+v", parsed)
	}
	if !parsed[0].StartTime.Time.Equal(start) || !parsed[0].EndTime.Time.Equal(end) {
		t.Fatalf("times = %v - %v, want %v - %v", parsed[0].StartTime.Time, parsed[0].EndTime.Time, start, end)
	}
}

func TestParseICSIgnoresIncompleteEvents(t *testing.T) {
	raw := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:No start\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20260302T090000Z\r\nDTEND:20260302T100000Z\r\nSUMMARY:Good\r\nEND:VEVENT\r\n" +
		"garbage\r\nEND:VCALENDAR\r\n"

	parsed := parseICS(raw)
	if len(parsed) != 1 || parsed[0].Name != "Good" {
		t.Fatalf("expected only the complete event, got %+v", parsed)
	}
}

func TestCalendarFeedToken(t *testing.T) {
	original := env.Env.SessionSecret
	env.Env.SessionSecret = "test-session-secret"
	defer func() { env.Env.SessionSecret = original }()

	userId := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	workspaceId := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	token := calendarFeedToken(userId, workspaceId)
	gotUser, gotWorkspace, err := parseCalendarFeedToken(token)
	if err != nil || gotUser != userId || gotWorkspace != workspaceId {
		t.Fatalf("token round trip = %v %v %v", gotUser, gotWorkspace, err)
	}

	if _, _, err := parseCalendarFeedToken(token + "x"); err == nil {
		t.Fatal("a tampered token must be rejected")
	}
	if _, _, err := parseCalendarFeedToken("not-a-token"); err == nil {
		t.Fatal("garbage must be rejected")
	}
}
