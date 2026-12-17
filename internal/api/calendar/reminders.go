package calendar

import (
	"context"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/services/notifications"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const calendarReminderInterval = 15 * time.Minute

// the longest reminder offered is one day before the event
const maxCalendarReminderLead = 24 * time.Hour

// StartCalendarReminderWorker sends event reminders on a tick; accuracy is tick-level, not minute-level.
func StartCalendarReminderWorker() {
	go func() {
		ticker := time.NewTicker(calendarReminderInterval)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := dbx.GetPostgresDB()
			if err != nil {
				continue
			}
			SendCalendarReminders(context.Background(), repository.New(pgConn), time.Now())
		}
	}()
}

// SendCalendarReminders claims each due reminder once; claims are per occurrence and recipient, so ticks repeat safely.
func SendCalendarReminders(ctx context.Context, queries *repository.Queries, now time.Time) {
	windowEnd := now.Add(maxCalendarReminderLead + calendarReminderInterval)
	events, err := queries.ListCalendarEventsForReminder(ctx, repository.ListCalendarEventsForReminderParams{
		WindowStart: pgtype.Timestamptz{Time: now, Valid: true},
		WindowEnd:   pgtype.Timestamptz{Time: windowEnd, Valid: true},
	})
	if err != nil {
		return
	}

	expanded := expandCalendarEvents(events, skippedOccurrences(ctx, queries, events), pgtype.Timestamptz{Time: now, Valid: true}, pgtype.Timestamptz{Time: windowEnd, Valid: true})
	for _, event := range expanded {
		if !calendarReminderDue(now, event.StartTime.Time, int(event.ReminderMinutes)) {
			continue
		}
		participants, err := queries.GetCalendarEventParticipantsByEventIds(ctx, []uuid.UUID{event.ID})
		if err != nil {
			continue
		}
		for _, participant := range participants {
			claimed, err := queries.ClaimCalendarReminder(ctx, repository.ClaimCalendarReminderParams{
				EventID:        event.ID,
				OccurrenceTime: event.StartTime,
				UserID:         participant.UserID,
			})
			if err != nil || claimed == 0 {
				continue
			}
			notifications.NotifyCalendarReminder(ctx, queries, event, participant.UserID)
		}
	}
}

// calendarReminderDue reports a reminder fires in this tick: time passed but not older than one tick (outages skip it).
func calendarReminderDue(now, start time.Time, minutes int) bool {
	if minutes <= 0 {
		return false
	}
	remindAt := start.Add(-time.Duration(minutes) * time.Minute)
	return !remindAt.After(now) && remindAt.After(now.Add(-calendarReminderInterval))
}
