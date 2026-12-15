package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// CalendarEventParticipant is one person on an event, with their invite state.
type CalendarEventParticipant struct {
	EventID      uuid.UUID `json:"event_id"`
	UserID       uuid.UUID `json:"user_id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	InviteStatus *int32    `json:"invite_status"`
}

func CalendarEventParticipantFromRow(row repository.GetCalendarEventParticipantsByEventIdsRow) CalendarEventParticipant {
	return CalendarEventParticipant{
		EventID:      row.EventID,
		UserID:       row.UserID,
		Name:         row.Name,
		Email:        row.Email,
		InviteStatus: row.InviteStatus,
	}
}

func CalendarEventParticipantsFromRows(rows []repository.GetCalendarEventParticipantsByEventIdsRow) []CalendarEventParticipant {
	out := make([]CalendarEventParticipant, 0, len(rows))
	for _, row := range rows {
		out = append(out, CalendarEventParticipantFromRow(row))
	}
	return out
}

// CalendarEvent is one event row plus the people on it, so the UI can describe
// a meeting without one request per event.
type CalendarEvent struct {
	ID              uuid.UUID                  `json:"id"`
	Deleted         *bool                      `json:"deleted"`
	CreatedAt       time.Time                  `json:"created_at"`
	Name            string                     `json:"name"`
	IsPrivate       *bool                      `json:"is_private"`
	StartTime       time.Time                  `json:"start_time"`
	EndTime         time.Time                  `json:"end_time"`
	RecurrenceRule  *string                    `json:"recurrence_rule"`
	Description     *string                    `json:"description"`
	CreatedByID     uuid.UUID                  `json:"created_by_id"`
	WorkspaceID     uuid.UUID                  `json:"workspace_id"`
	Location        *string                    `json:"location"`
	IsAllDay        bool                       `json:"is_all_day"`
	Color           *string                    `json:"color"`
	ReminderMinutes int32                      `json:"reminder_minutes"`
	Participants    []CalendarEventParticipant `json:"participants"`
}

func CalendarEventFromModel(event repository.CalendarEvent) CalendarEvent {
	return CalendarEvent{
		ID:              event.ID,
		Deleted:         event.Deleted,
		CreatedAt:       event.CreatedAt.Time,
		Name:            event.Name,
		IsPrivate:       event.IsPrivate,
		StartTime:       event.StartTime.Time,
		EndTime:         event.EndTime.Time,
		RecurrenceRule:  event.RecurrenceRule,
		Description:     event.Description,
		CreatedByID:     event.CreatedByID,
		WorkspaceID:     event.WorkspaceID,
		Location:        event.Location,
		IsAllDay:        event.IsAllDay,
		Color:           event.Color,
		ReminderMinutes: event.ReminderMinutes,
		Participants:    []CalendarEventParticipant{},
	}
}

// CalendarEventException is one overridden occurrence of a recurring event.
type CalendarEventException struct {
	ID             uuid.UUID `json:"id"`
	EventID        uuid.UUID `json:"event_id"`
	OccurrenceTime time.Time `json:"occurrence_time"`
	Action         int32     `json:"action"`
	CreatedByID    uuid.UUID `json:"created_by_id"`
}

func CalendarEventExceptionFromModel(exception repository.CalendarEventException) CalendarEventException {
	return CalendarEventException{
		ID:             exception.ID,
		EventID:        exception.EventID,
		OccurrenceTime: exception.OccurrenceTime.Time,
		Action:         exception.Action,
		CreatedByID:    exception.CreatedByID,
	}
}

// CalendarEventInvite is one attendee's invitation to an event.
type CalendarEventInvite struct {
	ID          uuid.UUID `json:"id"`
	EventID     uuid.UUID `json:"event_id"`
	UserID      uuid.UUID `json:"user_id"`
	Status      int32     `json:"status"`
	CreatedByID uuid.UUID `json:"created_by_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func CalendarEventInviteFromModel(invite repository.CalendarEventInvite) CalendarEventInvite {
	return CalendarEventInvite{
		ID:          invite.ID,
		EventID:     invite.EventID,
		UserID:      invite.UserID,
		Status:      invite.Status,
		CreatedByID: invite.CreatedByID,
		CreatedAt:   invite.CreatedAt.Time,
	}
}

// CalendarFeedToken is the signed token of the user's calendar feed URL.
type CalendarFeedToken struct {
	Token string `json:"token"`
}
