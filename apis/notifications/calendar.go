package notifications

import (
	"context"
	"fmt"

	"bizMate/i18n"
	"bizMate/repository"
	notificationservice "bizMate/services/notifications"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const CalendarEventCategory = "calendar_event"

const notify_calendar = "notify_calendar"

// calendarNotification is one inbox row to create, localized for its recipient.
type calendarNotification struct {
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	TitleKey    string
	BodyKey     string
	Data        map[string]interface{}
	Link        string
	EntityID    uuid.UUID
}

// sendCalendarNotification respects preferences and drops removed members; failures never affect the event itself.
func sendCalendarNotification(ctx context.Context, queries *repository.Queries, notification calendarNotification) {
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      notification.UserID,
		WorkspaceID: notification.WorkspaceID,
	})
	if err != nil || !member {
		return
	}

	user, err := queries.GetUserById(ctx, notification.UserID)
	if err != nil {
		return
	}

	stored, err := queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
		UserID:      notification.UserID,
		WorkspaceID: notification.WorkspaceID,
	})
	if err != nil {
		return
	}
	inApp, email := notificationservice.ResolveNotificationDelivery(stored, CalendarEventCategory)
	if !inApp && !email {
		return
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return
	}

	if _, err := queries.CreateNotification(ctx, repository.CreateNotificationParams{
		ID:           id,
		WorkspaceID:  notification.WorkspaceID,
		UserID:       notification.UserID,
		Category:     CalendarEventCategory,
		Title:        i18n.ToLocalStringInLang(user.Locale, notification.TitleKey, notification.Data),
		Body:         i18n.ToLocalStringInLang(user.Locale, notification.BodyKey, notification.Data),
		Link:         notification.Link,
		EntityID:     pgtype.UUID{Bytes: notification.EntityID, Valid: true},
		InApp:        inApp,
		PendingEmail: email,
	}); err != nil {
		go utils.LogError(
			notify_calendar,
			user.Email,
			notification.WorkspaceID,
			repository.CalendarEventObjectType,
			repository.LogData{"error": "could not create calendar notification: " + err.Error(), "event_id": notification.EntityID.String()},
		)
	}
}

func calendarLink(workspaceId, recipientId uuid.UUID) string {
	return fmt.Sprintf("/app/%s/calendar/%s", workspaceId, recipientId)
}

// NotifyCalendarInvite tells each newly invited attendee, not the organiser.
func NotifyCalendarInvite(ctx context.Context, queries *repository.Queries, event repository.CalendarEvent, actorId uuid.UUID, inviteeIds []uuid.UUID) {
	for _, inviteeId := range inviteeIds {
		if inviteeId == actorId {
			continue
		}
		sendCalendarNotification(ctx, queries, calendarNotification{
			WorkspaceID: event.WorkspaceID,
			UserID:      inviteeId,
			TitleKey:    "Invitation: {{.Event}}",
			BodyKey:     "You were invited to a calendar event.",
			Data:        map[string]interface{}{"Event": event.Name},
			Link:        calendarLink(event.WorkspaceID, inviteeId),
			EntityID:    event.ID,
		})
	}
}

// NotifyCalendarUpdated tells everyone on the event about a change.
func NotifyCalendarUpdated(ctx context.Context, queries *repository.Queries, event repository.CalendarEvent, actorId uuid.UUID, recipientIds []uuid.UUID) {
	for _, recipientId := range recipientIds {
		if recipientId == actorId {
			continue
		}
		sendCalendarNotification(ctx, queries, calendarNotification{
			WorkspaceID: event.WorkspaceID,
			UserID:      recipientId,
			TitleKey:    "Updated: {{.Event}}",
			BodyKey:     "An event you are part of was updated.",
			Data:        map[string]interface{}{"Event": event.Name},
			Link:        calendarLink(event.WorkspaceID, recipientId),
			EntityID:    event.ID,
		})
	}
}

// NotifyCalendarReminder reminds one recipient that an event starts soon.
func NotifyCalendarReminder(ctx context.Context, queries *repository.Queries, event repository.CalendarEvent, recipientId uuid.UUID) {
	sendCalendarNotification(ctx, queries, calendarNotification{
		WorkspaceID: event.WorkspaceID,
		UserID:      recipientId,
		TitleKey:    "Reminder: {{.Event}}",
		BodyKey:     "The event starts soon.",
		Data:        map[string]interface{}{"Event": event.Name},
		Link:        calendarLink(event.WorkspaceID, recipientId),
		EntityID:    event.ID,
	})
}

// NotifyCalendarCancelled tells everyone on the event that it was deleted.
func NotifyCalendarCancelled(ctx context.Context, queries *repository.Queries, event repository.CalendarEvent, actorId uuid.UUID, recipientIds []uuid.UUID) {
	for _, recipientId := range recipientIds {
		if recipientId == actorId {
			continue
		}
		sendCalendarNotification(ctx, queries, calendarNotification{
			WorkspaceID: event.WorkspaceID,
			UserID:      recipientId,
			TitleKey:    "Cancelled: {{.Event}}",
			BodyKey:     "An event you are part of was cancelled.",
			Data:        map[string]interface{}{"Event": event.Name},
			Link:        calendarLink(event.WorkspaceID, recipientId),
			EntityID:    event.ID,
		})
	}
}
