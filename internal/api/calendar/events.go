package calendar

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/notifications"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// calendarRangeFallback computes a view's window when the client sends no explicit start/end.
type calendarRangeFallback func(r *http.Request) (pgtype.Timestamptz, pgtype.Timestamptz, error)

// getCalendarEvents serves one calendar view: an explicit local-time window wins over the view's fallback range.
func getCalendarEvents(w http.ResponseWriter, r *http.Request, fallback calendarRangeFallback) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	requestedUserId, err := requestedUserIdToUuid(r.URL.Query().Get("user_id"), userId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid user id"))
	}

	fallbackStart, fallbackEnd, err := fallback(r)
	if err != nil {
		return err
	}
	startTime, endTime, err := requestedRangeOrFallback(r, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}

	queries := httpx.QueriesFromContext(r.Context())
	events, err := queries.GetCalendarEventsInRangeByWorkspace(r.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   requestedUserId == userId,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(w, r, queries, events, startTime, endTime)
}

func getCalendarEventsByMonth(w http.ResponseWriter, r *http.Request) error {
	return getCalendarEvents(w, r, func(r *http.Request) (pgtype.Timestamptz, pgtype.Timestamptz, error) {
		monthNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("month"), int(time.Now().Month()))
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid month number"))
		}
		yearNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("year"), time.Now().Year())
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid year number"))
		}
		start, end := getMonthStartAndEnd(yearNumber, monthNumber)
		return start, end, nil
	})
}

func getCalendarEventsByWeek(w http.ResponseWriter, r *http.Request) error {
	return getCalendarEvents(w, r, func(r *http.Request) (pgtype.Timestamptz, pgtype.Timestamptz, error) {
		yearNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("year"), time.Now().Year())
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid year number"))
		}
		_, currentWeek := time.Now().ISOWeek()
		weekNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("week"), currentWeek)
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid week number"))
		}
		start, end := getWeekStartAndEnd(yearNumber, weekNumber)
		return start, end, nil
	})
}

func getCalendarEventsByDay(w http.ResponseWriter, r *http.Request) error {
	return getCalendarEvents(w, r, func(r *http.Request) (pgtype.Timestamptz, pgtype.Timestamptz, error) {
		yearNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("year"), time.Now().Year())
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid year number"))
		}
		monthNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("month"), int(time.Now().Month()))
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid month number"))
		}
		dayNumber, err := monthOrYearStringToNumber(r.URL.Query().Get("day"), time.Now().Day())
		if err != nil {
			return pgtype.Timestamptz{}, pgtype.Timestamptz{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid day number"))
		}
		start, end := getDayStartAndEnd(yearNumber, monthNumber, dayNumber)
		return start, end, nil
	})
}

func getSingleCalendarEventById(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	eventId := r.PathValue("eventId")
	if eventId == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid event id"))
	}

	eventIdUuid, err := uuid.Parse(eventId)
	if err != nil || eventIdUuid == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid event id"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	event, err := queries.GetCalendarEventById(r.Context(), repository.GetCalendarEventByIdParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
		UserID:      userId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	withParticipants, err := attachCalendarParticipants(r.Context(), queries, []repository.CalendarEvent{event})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(withParticipants[0], i18n.ToLocalStringCtx(r.Context(), "Calendar event fetched successfully")),
	)
	return nil
}

func createCalendarEvent(w http.ResponseWriter, r *http.Request) error {
	userEmail := authn.UserEmailFromContext(r.Context())
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateCalendarEventReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(create_event, userEmail, workspaceId, repository.CalendarEventObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	startTime, endTime, err := parseEventTimes(reqBody.StartTime, reqBody.EndTime)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), err.Error()))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := httpx.QueriesFromContext(r.Context())
	attendeeIds, err := resolvedAttendeeIds(r.Context(), queries, workspaceId, reqBody.AttendeeIDs, reqBody.AttendeeRoleIDs)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	tx, txQueries, err := httpx.BeginTx(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	if err := createCalendarEventRow(r.Context(), txQueries, calendarEventParamsFromBody(
		workspaceId, id, userId, reqBody, startTime, endTime,
		shared.Ternary(reqBody.RecurrenceRule != "", &reqBody.RecurrenceRule, (*string)(nil)),
	), attendeeIds); err != nil {
		go jobs.LogErrorFor(create_event, userEmail, workspaceId, repository.CalendarEventObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		go jobs.LogErrorFor(create_event, userEmail, workspaceId, repository.CalendarEventObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	notifications.NotifyCalendarInvite(r.Context(), queries, repository.CalendarEvent{
		ID:          id,
		Name:        reqBody.Name,
		WorkspaceID: workspaceId,
		CreatedByID: userId,
	}, userId, attendeeIds)
	dispatchCalendarTrigger("created", id, workspaceId, reqBody.Name, startTime, endTime, attendeeIds, "calendar_event_created:"+id.String())

	go jobs.LogInfo(
		create_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"id": id.String(), "name": reqBody.Name},
	)
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(id, i18n.ToLocalStringCtx(r.Context(), "Calendar event created successfully")),
	)
	return nil
}

func updateCalendarEvent(w http.ResponseWriter, r *http.Request) error {
	userEmail := authn.UserEmailFromContext(r.Context())
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.UpdateCalendarEventReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(update_event, userEmail, workspaceId, repository.CalendarEventObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	startTime, endTime, err := parseEventTimes(reqBody.StartTime, reqBody.EndTime)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), err.Error()))
	}

	queries := httpx.QueriesFromContext(r.Context())
	attendeeIds, err := resolvedAttendeeIds(r.Context(), queries, workspaceId, reqBody.AttendeeIDs, reqBody.AttendeeRoleIDs)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	tx, txQueries, err := httpx.BeginTx(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())

	meta, err := txQueries.GetCalendarEventMeta(r.Context(), repository.GetCalendarEventMetaParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !canManageCalendarEvent(r, meta.CreatedByID, userId) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot edit this event"))
	}

	// a recurring event can be changed for one occurrence, from here on, or entirely; one-off events have nothing to split
	scope := reqBody.EditScope
	if meta.RecurrenceRule == nil || *meta.RecurrenceRule == "" {
		scope = ""
	}
	if scope == "this" || scope == "future" {
		if err := splitRecurringEvent(r.Context(), txQueries, reqBody.EventId, workspaceId, userId, *meta.RecurrenceRule, reqBody.OccurrenceTime, scope); err != nil {
			return err
		}

		// the occurrence (or the rest of the series) starts life as its own event
		newEventId, err := shared.GenerateUuidV7()
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		newRule := shared.Ternary(scope == "future" && reqBody.RecurrenceRule != "", &reqBody.RecurrenceRule, (*string)(nil))
		if err := createCalendarEventRow(r.Context(), txQueries, calendarEventParamsFromBody(
			workspaceId, newEventId, userId, createBodyFromUpdate(reqBody), startTime, endTime, newRule,
		), attendeeIds); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		if err := tx.Commit(r.Context()); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}

		notifications.NotifyCalendarInvite(r.Context(), queries, repository.CalendarEvent{
			ID:          newEventId,
			Name:        reqBody.Name,
			WorkspaceID: workspaceId,
			CreatedByID: userId,
		}, userId, attendeeIds)
		dispatchCalendarTrigger("created", newEventId, workspaceId, reqBody.Name, startTime, endTime, attendeeIds, "calendar_event_created:"+newEventId.String())
		httpx.SendJSON(w, http.StatusOK,
			httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event updated successfully")),
		)
		return nil
	}

	previousParticipants, err := txQueries.GetCalendarEventParticipantsByEventIds(r.Context(), []uuid.UUID{reqBody.EventId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	previouslyOnEvent := map[uuid.UUID]bool{}
	for _, participant := range previousParticipants {
		previouslyOnEvent[participant.UserID] = true
	}
	newlyAdded := make([]uuid.UUID, 0, len(attendeeIds))
	for _, attendeeId := range attendeeIds {
		if !previouslyOnEvent[attendeeId] {
			newlyAdded = append(newlyAdded, attendeeId)
		}
	}

	if err := txQueries.UpdateCalendarEvent(r.Context(), repository.UpdateCalendarEventParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
		Name:        reqBody.Name,
		Description: &reqBody.Description,
		StartTime:   startTime,
		EndTime:     endTime,
		IsPrivate:   reqBody.IsPrivate,
		RecurrenceRule: shared.Ternary(
			reqBody.RecurrenceRule != "",
			&reqBody.RecurrenceRule,
			(*string)(nil),
		),
		Location:        shared.Ternary(reqBody.Location != "", &reqBody.Location, (*string)(nil)),
		IsAllDay:        reqBody.IsAllDay,
		Color:           shared.Ternary(reqBody.Color != "", &reqBody.Color, (*string)(nil)),
		ReminderMinutes: reqBody.ReminderMinutes,
	}); err != nil {
		go jobs.LogErrorFor(update_event, userEmail, workspaceId, repository.CalendarEventObjectType, err, repository.LogData{"event_id": reqBody.EventId.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	// replace the attendee set; the creator stays a participant so a private event never loses access for its owner
	if err := txQueries.DeleteCalendarEventParticipants(r.Context(), reqBody.EventId); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := saveCalendarParticipants(r.Context(), txQueries, reqBody.EventId, userId, append(attendeeIds, meta.CreatedByID)); err != nil {
		go jobs.LogErrorFor(update_event, userEmail, workspaceId, repository.CalendarEventObjectType, err, repository.LogData{"event_id": reqBody.EventId.String()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.DeleteCalendarEventInvitesExcept(r.Context(), repository.DeleteCalendarEventInvitesExceptParams{
		EventID:     reqBody.EventId,
		KeepUserIds: attendeeIds,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := saveCalendarInvites(r.Context(), txQueries, reqBody.EventId, meta.CreatedByID, attendeeIds); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	event := repository.CalendarEvent{
		ID:          meta.ID,
		Name:        meta.Name,
		WorkspaceID: meta.WorkspaceID,
		CreatedByID: meta.CreatedByID,
	}
	currentParticipants, err := queries.GetCalendarEventParticipantsByEventIds(r.Context(), []uuid.UUID{reqBody.EventId})
	if err != nil {
		currentParticipants = nil
	}
	newlyAddedSet := map[uuid.UUID]bool{}
	for _, attendeeId := range newlyAdded {
		newlyAddedSet[attendeeId] = true
	}
	updateRecipients := make([]uuid.UUID, 0, len(currentParticipants))
	for _, participantId := range participantIds(currentParticipants) {
		if !newlyAddedSet[participantId] {
			updateRecipients = append(updateRecipients, participantId)
		}
	}
	notifications.NotifyCalendarInvite(r.Context(), queries, event, userId, newlyAdded)
	notifications.NotifyCalendarUpdated(r.Context(), queries, event, userId, updateRecipients)
	dispatchCalendarTrigger("updated", reqBody.EventId, workspaceId, reqBody.Name, startTime, endTime, attendeeIds, fmt.Sprintf("calendar_event_updated:%s:%d", reqBody.EventId, startTime.Time.UnixNano()))

	go jobs.LogInfo(
		update_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"event_id": reqBody.EventId.String(), "name": reqBody.Name},
	)
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event updated successfully")),
	)
	return nil
}

func deleteCalendarEvent(w http.ResponseWriter, r *http.Request) error {
	userEmail := authn.UserEmailFromContext(r.Context())
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	eventId := r.PathValue("eventId")
	eventIdUuid, err := shared.StringToUuid(eventId)
	if err != nil || eventIdUuid == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid event id"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	meta, err := queries.GetCalendarEventMeta(r.Context(), repository.GetCalendarEventMetaParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !canManageCalendarEvent(r, meta.CreatedByID, userId) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot delete this event"))
	}

	// deleting a recurring event can remove one occurrence, the rest of the series, or the whole thing
	deleteBody := contracts.DeleteCalendarEventReqBody{}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest)
	}
	if len(body) > 0 {
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err := httpx.ParseBodyAndValidateHTTP(r, &deleteBody); err != nil {
			return httpx.NewError(http.StatusBadRequest, err.Error())
		}
	}
	if (deleteBody.DeleteScope == "this" || deleteBody.DeleteScope == "future") && meta.RecurrenceRule != nil && *meta.RecurrenceRule != "" {
		if err := splitRecurringEvent(r.Context(), queries, eventIdUuid, workspaceId, userId, *meta.RecurrenceRule, deleteBody.OccurrenceTime, deleteBody.DeleteScope); err != nil {
			return err
		}
		httpx.SendJSON(w, http.StatusOK,
			httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event deleted successfully")),
		)
		return nil
	}

	participants, err := queries.GetCalendarEventParticipantsByEventIds(r.Context(), []uuid.UUID{eventIdUuid})
	if err != nil {
		participants = nil
	}
	if err := queries.DeleteCalendarEvent(r.Context(), repository.DeleteCalendarEventParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
	}); err != nil {
		go jobs.LogErrorFor(delete_event, userEmail, workspaceId, repository.CalendarEventObjectType, err, repository.LogData{"event_id": eventId})
		return httpx.NewError(http.StatusInternalServerError)
	}

	notifications.NotifyCalendarCancelled(r.Context(), queries, repository.CalendarEvent{
		ID:          meta.ID,
		Name:        meta.Name,
		WorkspaceID: meta.WorkspaceID,
		CreatedByID: meta.CreatedByID,
	}, userId, participantIds(participants))

	go jobs.LogInfo(
		delete_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"event_id": eventId},
	)
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event deleted successfully")),
	)
	return nil
}

// respondToCalendarInvite lets an invitee accept or decline regardless of event edit permission: the invite is theirs.
func respondToCalendarInvite(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.RespondCalendarInviteReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	if _, err := queries.GetCalendarEventMeta(r.Context(), repository.GetCalendarEventMetaParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	status := int32(-1) // 0=pending, 1=accepted, -1=rejected
	if reqBody.Accepted {
		status = 1
	}
	rows, err := queries.UpdateCalendarEventInviteStatus(r.Context(), repository.UpdateCalendarEventInviteStatusParams{
		EventID: reqBody.EventId,
		UserID:  userId,
		Status:  status,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Invite response saved")),
	)
	return nil
}
