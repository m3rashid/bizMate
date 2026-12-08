package calendar

import (
	"bizMate/repository"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/teambition/rrule-go"
)

const create_event = "create_event"
const update_event = "update_event"
const delete_event = "delete_event"

// parseEventTimes parses the RFC3339 timestamps the frontend submits and
// requires the event to end after it starts.
func parseEventTimes(startTimeRaw, endTimeRaw string) (pgtype.Timestamptz, pgtype.Timestamptz, error) {
	startTime, err := time.Parse(time.RFC3339, startTimeRaw)
	if err != nil {
		return pgtype.Timestamptz{}, pgtype.Timestamptz{}, errors.New("Invalid start time")
	}
	endTime, err := time.Parse(time.RFC3339, endTimeRaw)
	if err != nil {
		return pgtype.Timestamptz{}, pgtype.Timestamptz{}, errors.New("Invalid end time")
	}
	if !endTime.After(startTime) {
		return pgtype.Timestamptz{}, pgtype.Timestamptz{}, errors.New("End time must be after start time")
	}

	return pgtype.Timestamptz{Time: startTime, Valid: true}, pgtype.Timestamptz{Time: endTime, Valid: true}, nil
}

// expandCalendarEvents materializes recurring events into per-occurrence rows
// within the window, so the views render repeats like any other event. A
// malformed or unparseable rule degrades to the single stored occurrence
// rather than failing the whole calendar.
//
// Both loops are capped: a crafted rule (FREQ=SECONDLY) would otherwise
// materialize ~2.6M rows for a month view and OOM the handler, and a rule
// with long pre-window history would burn CPU iterating to the window.
const (
	// rows one recurring event may contribute to a view
	maxRecurrenceRowsPerEvent = 500
	// iterator steps allowed per rule, including pre-window skips
	maxRecurrenceIterations = 100000
)

func expandCalendarEvents(events []repository.CalendarEvent, windowStart, windowEnd pgtype.Timestamptz) []repository.CalendarEvent {
	expanded := []repository.CalendarEvent{}
	for _, event := range events {
		if event.RecurrenceRule == nil || *event.RecurrenceRule == "" {
			expanded = append(expanded, event)
			continue
		}

		rule, err := rrule.StrToRRule(*event.RecurrenceRule)
		if err != nil {
			expanded = append(expanded, event)
			continue
		}
		rule.DTStart(event.StartTime.Time)

		duration := event.EndTime.Time.Sub(event.StartTime.Time)
		next := rule.Iterator()
		rows := 0
		for iterated := 0; iterated < maxRecurrenceIterations; iterated++ {
			occurrenceStart, ok := next()
			if !ok || occurrenceStart.After(windowEnd.Time) {
				break
			}
			if occurrenceStart.Before(windowStart.Time) {
				continue
			}
			if rows >= maxRecurrenceRowsPerEvent {
				break
			}
			rows++

			occurrence := event
			occurrence.StartTime = pgtype.Timestamptz{Time: occurrenceStart, Valid: true}
			occurrence.EndTime = pgtype.Timestamptz{Time: occurrenceStart.Add(duration), Valid: true}
			expanded = append(expanded, occurrence)
		}
	}
	return expanded
}

type createCalendarEventReqBody struct {
	Name        string `json:"name" validate:"required,min=2,max=100"`
	Description string `json:"description" validate:"max=2000"`
	StartTime   string `json:"start_time" validate:"required"`
	EndTime     string `json:"end_time" validate:"required"`
	IsPrivate   *bool  `json:"is_private"`
	// iCal-style rule, e.g. "FREQ=WEEKLY"; empty/absent = one-off event.
	// shortcut: occurrence-level exceptions (skip/modify one date) are not
	// implemented — editing or deleting acts on the whole series
	RecurrenceRule string `json:"recurrence_rule" validate:"max=500"`
}

type updateCalendarEventReqBody struct {
	createCalendarEventReqBody
	EventId uuid.UUID `json:"event_id" validate:"required"`
}

func getDayStartAndEnd(year int, month int, day int) (pgtype.Timestamptz, pgtype.Timestamptz) {
	start := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1).Add(-time.Nanosecond)

	startTime := pgtype.Timestamptz{Time: start, Valid: true}
	endTime := pgtype.Timestamptz{Time: end, Valid: true}

	return startTime, endTime
}

func getMonthStartAndEnd(year int, month int) (pgtype.Timestamptz, pgtype.Timestamptz) {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0).Add(-time.Nanosecond)

	startTime := pgtype.Timestamptz{Time: start, Valid: true}
	endTime := pgtype.Timestamptz{Time: end, Valid: true}

	return startTime, endTime
}

func getWeekStartAndEnd(year int, week int) (pgtype.Timestamptz, pgtype.Timestamptz) {
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	start = start.AddDate(0, 0, (week-1)*7-int(start.Weekday()))
	end := start.AddDate(0, 0, 7).Add(-time.Nanosecond)

	startTime := pgtype.Timestamptz{Time: start, Valid: true}
	endTime := pgtype.Timestamptz{Time: end, Valid: true}

	return startTime, endTime
}

func monthOrYearStringToNumber(monthOrYear string, defaultVal int) (int, error) {
	if monthOrYear == "" {
		return defaultVal, nil
	}

	monthOrYearNumber, err := strconv.Atoi(monthOrYear)
	if err != nil {
		return 0, err
	}
	return monthOrYearNumber, nil
}

func requestedUserIdToUuid(requestUserId string, currentUserId uuid.UUID) (uuid.UUID, error) {
	if requestUserId == "" {
		return currentUserId, nil
	}

	requestedUserId, err := uuid.Parse(requestUserId)
	if err != nil || requestedUserId == uuid.Nil {
		return uuid.Nil, err
	}

	return requestedUserId, nil
}
