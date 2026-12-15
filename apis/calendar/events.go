package calendar

import (
	"bizMate/apis/notifications"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func getCalendarEventsByMonth(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_monthNumber := r.URL.Query().Get("month")
	_yearNumber := r.URL.Query().Get("year")
	_requestedUserId := r.URL.Query().Get("user_id")

	requestedUserId, err := requestedUserIdToUuid(_requestedUserId, userId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid user id"))
	}

	monthNumber, err := monthOrYearStringToNumber(_monthNumber, int(time.Now().Month()))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid month number"))
	}

	yearNumber, err := monthOrYearStringToNumber(_yearNumber, time.Now().Year())
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid year number"))
	}

	fallbackStart, fallbackEnd := getMonthStartAndEnd(yearNumber, monthNumber)
	startTime, endTime, err := requestedRangeOrFallback(r, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}
	isPrivate := requestedUserId == userId

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)

	events, err := queries.GetCalendarEventsInRangeByWorkspace(r.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   isPrivate,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(w, r, queries, events, startTime, endTime)
}

func getCalendarEventsByWeek(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_yearNumber := r.URL.Query().Get("year")
	_weekNumber := r.URL.Query().Get("week")
	_requestedUserId := r.URL.Query().Get("user_id")

	requestedUserId, err := requestedUserIdToUuid(_requestedUserId, userId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid user id"))
	}

	yearNumber, err := monthOrYearStringToNumber(_yearNumber, time.Now().Year())
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid year number"))
	}

	_, currentWeek := time.Now().ISOWeek()
	weekNumber, err := monthOrYearStringToNumber(_weekNumber, currentWeek)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid week number"))
	}

	fallbackStart, fallbackEnd := getWeekStartAndEnd(yearNumber, weekNumber)
	startTime, endTime, err := requestedRangeOrFallback(r, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}
	isPrivate := requestedUserId == userId

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	events, err := queries.GetCalendarEventsInRangeByWorkspace(r.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   isPrivate,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(w, r, queries, events, startTime, endTime)
}

func getCalendarEventsByDay(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	_yearNumber := r.URL.Query().Get("year")
	_monthNumber := r.URL.Query().Get("month")
	_dayNumber := r.URL.Query().Get("day")
	_requestedUserId := r.URL.Query().Get("user_id")

	requestedUserId, err := requestedUserIdToUuid(_requestedUserId, userId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid user id"))
	}

	yearNumber, err := monthOrYearStringToNumber(_yearNumber, time.Now().Year())
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid year number"))
	}

	monthNumber, err := monthOrYearStringToNumber(_monthNumber, int(time.Now().Month()))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid month number"))
	}

	dayNumber, err := monthOrYearStringToNumber(_dayNumber, time.Now().Day())
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid day number"))
	}

	fallbackStart, fallbackEnd := getDayStartAndEnd(yearNumber, monthNumber, dayNumber)
	startTime, endTime, err := requestedRangeOrFallback(r, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}
	isPrivate := requestedUserId == userId

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	events, err := queries.GetCalendarEventsInRangeByWorkspace(r.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   isPrivate,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(w, r, queries, events, startTime, endTime)
}

func getSingleCalendarEventById(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	eventId := r.PathValue("eventId")
	if eventId == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid event id"))
	}

	eventIdUuid, err := uuid.Parse(eventId)
	if err != nil || eventIdUuid == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid event id"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	event, err := queries.GetCalendarEventById(r.Context(), repository.GetCalendarEventByIdParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
		UserID:      userId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	withParticipants, err := attachCalendarParticipants(r.Context(), queries, []repository.CalendarEvent{event})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(withParticipants[0], i18n.ToLocalStringCtx(r.Context(), "Calendar event fetched successfully")),
	)
	return nil
}

func createCalendarEvent(w http.ResponseWriter, r *http.Request) error {
	userEmail := utils.UserEmailFromContext(r.Context())
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateCalendarEventReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			create_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	startTime, endTime, err := parseEventTimes(reqBody.StartTime, reqBody.EndTime)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), err.Error()))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	attendeeIds, err := resolvedAttendeeIds(r.Context(), queries, workspaceId, reqBody.AttendeeIDs, reqBody.AttendeeRoleIDs)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)
	if err := createCalendarEventRow(r.Context(), txQueries, calendarEventParamsFromBody(
		workspaceId, id, userId, reqBody, startTime, endTime,
		utils.Ternary(reqBody.RecurrenceRule != "", &reqBody.RecurrenceRule, (*string)(nil)),
	), attendeeIds); err != nil {
		go utils.LogError(
			create_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		go utils.LogError(
			create_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	notifications.NotifyCalendarInvite(r.Context(), queries, repository.CalendarEvent{
		ID:          id,
		Name:        reqBody.Name,
		WorkspaceID: workspaceId,
		CreatedByID: userId,
	}, userId, attendeeIds)
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerCalendarEvent, repository.WorkflowTriggerConfig{
		"event":        "created",
		"event_id":     id.String(),
		"name":         reqBody.Name,
		"start_time":   startTime.Time.Format(time.RFC3339),
		"end_time":     endTime.Time.Format(time.RFC3339),
		"attendee_ids": utils.UUIDsToStrings(attendeeIds),
		"workspace_id": workspaceId.String(),
	}, "calendar_event_created:"+id.String())

	go utils.LogInfo(
		create_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"id": id.String(), "name": reqBody.Name},
	)
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(id, i18n.ToLocalStringCtx(r.Context(), "Calendar event created successfully")),
	)
	return nil
}

func updateCalendarEvent(w http.ResponseWriter, r *http.Request) error {
	userEmail := utils.UserEmailFromContext(r.Context())
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.UpdateCalendarEventReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			update_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	startTime, endTime, err := parseEventTimes(reqBody.StartTime, reqBody.EndTime)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), err.Error()))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	attendeeIds, err := resolvedAttendeeIds(r.Context(), queries, workspaceId, reqBody.AttendeeIDs, reqBody.AttendeeRoleIDs)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	meta, err := txQueries.GetCalendarEventMeta(r.Context(), repository.GetCalendarEventMetaParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}
	if !canManageCalendarEvent(r, meta.CreatedByID, userId) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot edit this event"))
	}

	// a recurring event can be changed for one occurrence, from here on, or
	// entirely; one-off events have nothing to split
	scope := reqBody.EditScope
	if meta.RecurrenceRule == nil || *meta.RecurrenceRule == "" {
		scope = ""
	}
	if scope == "this" || scope == "future" {
		occurrence, err := time.Parse(time.RFC3339, reqBody.OccurrenceTime)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid occurrence time"))
		}
		occurrenceTime := pgtype.Timestamptz{Time: occurrence, Valid: true}

		if scope == "this" {
			exceptionId, err := utils.GenerateUuidV7()
			if err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
			if err := txQueries.CreateCalendarEventException(r.Context(), repository.CreateCalendarEventExceptionParams{
				ID:             exceptionId,
				EventID:        reqBody.EventId,
				OccurrenceTime: occurrenceTime,
				Action:         0, // skip
				CreatedByID:    userId,
			}); err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
		} else {
			untilRule := withUntil(*meta.RecurrenceRule, occurrence.Add(-time.Second))
			if err := txQueries.UpdateCalendarEventRecurrenceRule(r.Context(), repository.UpdateCalendarEventRecurrenceRuleParams{
				ID:             reqBody.EventId,
				WorkspaceID:    workspaceId,
				RecurrenceRule: &untilRule,
			}); err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
		}

		// the occurrence (or the rest of the series) starts life as its own event
		newEventId, err := utils.GenerateUuidV7()
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		newRule := utils.Ternary(scope == "future" && reqBody.RecurrenceRule != "", &reqBody.RecurrenceRule, (*string)(nil))
		if err := createCalendarEventRow(r.Context(), txQueries, calendarEventParamsFromBody(
			workspaceId, newEventId, userId, createBodyFromUpdate(reqBody), startTime, endTime, newRule,
		), attendeeIds); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if err := tx.Commit(r.Context()); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}

		notifications.NotifyCalendarInvite(r.Context(), queries, repository.CalendarEvent{
			ID:          newEventId,
			Name:        reqBody.Name,
			WorkspaceID: workspaceId,
			CreatedByID: userId,
		}, userId, attendeeIds)
		go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerCalendarEvent, repository.WorkflowTriggerConfig{
			"event":        "created",
			"event_id":     newEventId.String(),
			"name":         reqBody.Name,
			"start_time":   startTime.Time.Format(time.RFC3339),
			"end_time":     endTime.Time.Format(time.RFC3339),
			"attendee_ids": utils.UUIDsToStrings(attendeeIds),
			"workspace_id": workspaceId.String(),
		}, "calendar_event_created:"+newEventId.String())
		utils.SendJSON(w, http.StatusOK,
			utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event updated successfully")),
		)
		return nil
	}

	previousParticipants, err := txQueries.GetCalendarEventParticipantsByEventIds(r.Context(), []uuid.UUID{reqBody.EventId})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
		RecurrenceRule: utils.Ternary(
			reqBody.RecurrenceRule != "",
			&reqBody.RecurrenceRule,
			(*string)(nil),
		),
		Location:        utils.Ternary(reqBody.Location != "", &reqBody.Location, (*string)(nil)),
		IsAllDay:        reqBody.IsAllDay,
		Color:           utils.Ternary(reqBody.Color != "", &reqBody.Color, (*string)(nil)),
		ReminderMinutes: reqBody.ReminderMinutes,
	}); err != nil {
		go utils.LogError(
			update_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error(), "event_id": reqBody.EventId.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	// replace the attendee set; the event creator stays a participant so a
	// private event never loses access for the person who owns it
	if err := txQueries.DeleteCalendarEventParticipants(r.Context(), reqBody.EventId); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := saveCalendarParticipants(r.Context(), txQueries, reqBody.EventId, userId, append(attendeeIds, meta.CreatedByID)); err != nil {
		go utils.LogError(
			update_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error(), "event_id": reqBody.EventId.String()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.DeleteCalendarEventInvitesExcept(r.Context(), repository.DeleteCalendarEventInvitesExceptParams{
		EventID:     reqBody.EventId,
		KeepUserIds: attendeeIds,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := saveCalendarInvites(r.Context(), txQueries, reqBody.EventId, meta.CreatedByID, attendeeIds); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerCalendarEvent, repository.WorkflowTriggerConfig{
		"event":        "updated",
		"event_id":     reqBody.EventId.String(),
		"name":         reqBody.Name,
		"start_time":   startTime.Time.Format(time.RFC3339),
		"end_time":     endTime.Time.Format(time.RFC3339),
		"attendee_ids": utils.UUIDsToStrings(attendeeIds),
		"workspace_id": workspaceId.String(),
	}, fmt.Sprintf("calendar_event_updated:%s:%d", reqBody.EventId, startTime.Time.UnixNano()))

	go utils.LogInfo(
		update_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"event_id": reqBody.EventId.String(), "name": reqBody.Name},
	)
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event updated successfully")),
	)
	return nil
}

func deleteCalendarEvent(w http.ResponseWriter, r *http.Request) error {
	userEmail := utils.UserEmailFromContext(r.Context())
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	eventId := r.PathValue("eventId")
	eventIdUuid, err := utils.StringToUuid(eventId)
	if err != nil || eventIdUuid == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid event id"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	meta, err := queries.GetCalendarEventMeta(r.Context(), repository.GetCalendarEventMetaParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}
	if !canManageCalendarEvent(r, meta.CreatedByID, userId) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot delete this event"))
	}

	// deleting a recurring event can remove one occurrence, the rest of the
	// series, or the whole thing
	deleteBody := contracts.DeleteCalendarEventReqBody{}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest)
	}
	if len(body) > 0 {
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err := utils.ParseBodyAndValidateHTTP(r, &deleteBody); err != nil {
			return utils.NewError(http.StatusBadRequest, err.Error())
		}
	}
	if (deleteBody.DeleteScope == "this" || deleteBody.DeleteScope == "future") && meta.RecurrenceRule != nil && *meta.RecurrenceRule != "" {
		occurrence, err := time.Parse(time.RFC3339, deleteBody.OccurrenceTime)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid occurrence time"))
		}
		if deleteBody.DeleteScope == "this" {
			exceptionId, err := utils.GenerateUuidV7()
			if err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
			if err := queries.CreateCalendarEventException(r.Context(), repository.CreateCalendarEventExceptionParams{
				ID:             exceptionId,
				EventID:        eventIdUuid,
				OccurrenceTime: pgtype.Timestamptz{Time: occurrence, Valid: true},
				Action:         0, // skip
				CreatedByID:    userId,
			}); err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
		} else {
			untilRule := withUntil(*meta.RecurrenceRule, occurrence.Add(-time.Second))
			if err := queries.UpdateCalendarEventRecurrenceRule(r.Context(), repository.UpdateCalendarEventRecurrenceRuleParams{
				ID:             eventIdUuid,
				WorkspaceID:    workspaceId,
				RecurrenceRule: &untilRule,
			}); err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
		}
		utils.SendJSON(w, http.StatusOK,
			utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event deleted successfully")),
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
		go utils.LogError(
			delete_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error(), "event_id": eventId},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	notifications.NotifyCalendarCancelled(r.Context(), queries, repository.CalendarEvent{
		ID:          meta.ID,
		Name:        meta.Name,
		WorkspaceID: meta.WorkspaceID,
		CreatedByID: meta.CreatedByID,
	}, userId, participantIds(participants))

	go utils.LogInfo(
		delete_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"event_id": eventId},
	)
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Calendar event deleted successfully")),
	)
	return nil
}

// respondToCalendarInvite lets an invitee accept or decline, independent of the
// event edit permission: the invite is theirs.
func respondToCalendarInvite(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.RespondCalendarInviteReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if _, err := queries.GetCalendarEventMeta(r.Context(), repository.GetCalendarEventMetaParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown event"))
		}
		return utils.NewError(http.StatusInternalServerError)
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
		return utils.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Invite response saved")),
	)
	return nil
}
