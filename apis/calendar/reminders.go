package calendar

import (
	"context"
	"time"

	"bizMate/apis/notifications"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const calendarReminderInterval = 15 * time.Minute

// the longest reminder offered is one day before the event
const maxCalendarReminderLead = 24 * time.Hour

// StartCalendarReminderWorker sends event reminders on a tick. Reminders are
// accurate to the tick, not the minute.
func StartCalendarReminderWorker() {
	go func() {
		ticker := time.NewTicker(calendarReminderInterval)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := utils.GetPostgresDB()
			if err != nil {
				continue
			}
			SendCalendarReminders(context.Background(), repository.New(pgConn), time.Now())
		}
	}()
}

// SendCalendarReminders claims and sends each due reminder once. The claim row
// is per event occurrence and recipient, so the tick can repeat safely.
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

// calendarReminderDue reports whether a reminder fires in this tick: its time
// has passed but is not older than one tick (a longer outage skips it).
func calendarReminderDue(now, start time.Time, minutes int) bool {
	if minutes <= 0 {
		return false
	}
	remindAt := start.Add(-time.Duration(minutes) * time.Minute)
	return !remindAt.After(now) && remindAt.After(now.Add(-calendarReminderInterval))
}
