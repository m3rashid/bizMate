package calendar

import (
	"bizMate/apis/notifications"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func getCalendarEventsByMonth(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	_monthNumber := ctx.Query("month", "")
	_yearNumber := ctx.Query("year", "")
	_requestedUserId := ctx.Query("user_id", "")

	requestedUserId, err := requestedUserIdToUuid(_requestedUserId, userId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid user id"))
	}

	monthNumber, err := monthOrYearStringToNumber(_monthNumber, int(time.Now().Month()))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid month number"))
	}

	yearNumber, err := monthOrYearStringToNumber(_yearNumber, time.Now().Year())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid year number"))
	}

	fallbackStart, fallbackEnd := getMonthStartAndEnd(yearNumber, monthNumber)
	startTime, endTime, err := requestedRangeOrFallback(ctx, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}
	isPrivate := requestedUserId == userId

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)

	events, err := queries.GetCalendarEventsInRangeByWorkspace(ctx.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   isPrivate,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(ctx, queries, events, startTime, endTime)
}

func getCalendarEventsByWeek(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	_yearNumber := ctx.Query("year", "")
	_weekNumber := ctx.Query("week", "")
	_requestedUserId := ctx.Query("user_id", "")

	requestedUserId, err := requestedUserIdToUuid(_requestedUserId, userId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid user id"))
	}

	yearNumber, err := monthOrYearStringToNumber(_yearNumber, time.Now().Year())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid year number"))
	}

	_, currentWeek := time.Now().ISOWeek()
	weekNumber, err := monthOrYearStringToNumber(_weekNumber, currentWeek)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid week number"))
	}

	fallbackStart, fallbackEnd := getWeekStartAndEnd(yearNumber, weekNumber)
	startTime, endTime, err := requestedRangeOrFallback(ctx, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}
	isPrivate := requestedUserId == userId

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	events, err := queries.GetCalendarEventsInRangeByWorkspace(ctx.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   isPrivate,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(ctx, queries, events, startTime, endTime)
}

func getCalendarEventsByDay(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	_yearNumber := ctx.Query("year", "")
	_monthNumber := ctx.Query("month", "")
	_dayNumber := ctx.Query("day", "")
	_requestedUserId := ctx.Query("user_id", "")

	requestedUserId, err := requestedUserIdToUuid(_requestedUserId, userId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid user id"))
	}

	yearNumber, err := monthOrYearStringToNumber(_yearNumber, time.Now().Year())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid year number"))
	}

	monthNumber, err := monthOrYearStringToNumber(_monthNumber, int(time.Now().Month()))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid month number"))
	}

	dayNumber, err := monthOrYearStringToNumber(_dayNumber, time.Now().Day())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid day number"))
	}

	fallbackStart, fallbackEnd := getDayStartAndEnd(yearNumber, monthNumber, dayNumber)
	startTime, endTime, err := requestedRangeOrFallback(ctx, fallbackStart, fallbackEnd)
	if err != nil {
		return err
	}
	isPrivate := requestedUserId == userId

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	events, err := queries.GetCalendarEventsInRangeByWorkspace(ctx.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   isPrivate,
		WorkspaceID: workspaceId,
		UserID:      requestedUserId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return sendExpandedCalendarEvents(ctx, queries, events, startTime, endTime)
}

func getSingleCalendarEventById(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	eventId := ctx.Params("eventId")
	if eventId == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid event id"))
	}

	eventIdUuid, err := uuid.Parse(eventId)
	if err != nil || eventIdUuid == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid event id"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	event, err := queries.GetCalendarEventById(ctx.Context(), repository.GetCalendarEventByIdParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
		UserID:      userId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown event"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	withParticipants, err := attachCalendarParticipants(ctx.Context(), queries, []repository.CalendarEvent{event})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(withParticipants[0], i18n.ToLocalString(ctx, "Calendar event fetched successfully")),
	)
}

func createCalendarEvent(ctx *fiber.Ctx) error {
	userEmail := utils.GetUserEmailFromCtx(ctx)
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := contracts.CreateCalendarEventReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			create_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	startTime, endTime, err := parseEventTimes(reqBody.StartTime, reqBody.EndTime)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, err.Error()))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	attendeeIds, err := resolvedAttendeeIds(ctx.Context(), queries, workspaceId, reqBody.AttendeeIDs, reqBody.AttendeeRoleIDs)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)
	if err := createCalendarEventRow(ctx.Context(), txQueries, calendarEventParamsFromBody(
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		go utils.LogError(
			create_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	notifications.NotifyCalendarInvite(ctx.Context(), queries, repository.CalendarEvent{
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
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(id, i18n.ToLocalString(ctx, "Calendar event created successfully")),
	)
}

func updateCalendarEvent(ctx *fiber.Ctx) error {
	userEmail := utils.GetUserEmailFromCtx(ctx)
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := contracts.UpdateCalendarEventReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			update_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	startTime, endTime, err := parseEventTimes(reqBody.StartTime, reqBody.EndTime)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, err.Error()))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	attendeeIds, err := resolvedAttendeeIds(ctx.Context(), queries, workspaceId, reqBody.AttendeeIDs, reqBody.AttendeeRoleIDs)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	meta, err := txQueries.GetCalendarEventMeta(ctx.Context(), repository.GetCalendarEventMetaParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown event"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !canManageCalendarEvent(ctx, meta.CreatedByID, userId) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot edit this event"))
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
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid occurrence time"))
		}
		occurrenceTime := pgtype.Timestamptz{Time: occurrence, Valid: true}

		if scope == "this" {
			exceptionId, err := utils.GenerateUuidV7()
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
			if err := txQueries.CreateCalendarEventException(ctx.Context(), repository.CreateCalendarEventExceptionParams{
				ID:             exceptionId,
				EventID:        reqBody.EventId,
				OccurrenceTime: occurrenceTime,
				Action:         0, // skip
				CreatedByID:    userId,
			}); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
		} else {
			untilRule := withUntil(*meta.RecurrenceRule, occurrence.Add(-time.Second))
			if err := txQueries.UpdateCalendarEventRecurrenceRule(ctx.Context(), repository.UpdateCalendarEventRecurrenceRuleParams{
				ID:             reqBody.EventId,
				WorkspaceID:    workspaceId,
				RecurrenceRule: &untilRule,
			}); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
		}

		// the occurrence (or the rest of the series) starts life as its own event
		newEventId, err := utils.GenerateUuidV7()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		newRule := utils.Ternary(scope == "future" && reqBody.RecurrenceRule != "", &reqBody.RecurrenceRule, (*string)(nil))
		if err := createCalendarEventRow(ctx.Context(), txQueries, calendarEventParamsFromBody(
			workspaceId, newEventId, userId, createBodyFromUpdate(reqBody), startTime, endTime, newRule,
		), attendeeIds); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if err := tx.Commit(ctx.Context()); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		notifications.NotifyCalendarInvite(ctx.Context(), queries, repository.CalendarEvent{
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
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Calendar event updated successfully")),
		)
	}

	previousParticipants, err := txQueries.GetCalendarEventParticipantsByEventIds(ctx.Context(), []uuid.UUID{reqBody.EventId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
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

	if err := txQueries.UpdateCalendarEvent(ctx.Context(), repository.UpdateCalendarEventParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// replace the attendee set; the event creator stays a participant so a
	// private event never loses access for the person who owns it
	if err := txQueries.DeleteCalendarEventParticipants(ctx.Context(), reqBody.EventId); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := saveCalendarParticipants(ctx.Context(), txQueries, reqBody.EventId, userId, append(attendeeIds, meta.CreatedByID)); err != nil {
		go utils.LogError(
			update_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error(), "event_id": reqBody.EventId.String()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := txQueries.DeleteCalendarEventInvitesExcept(ctx.Context(), repository.DeleteCalendarEventInvitesExceptParams{
		EventID:     reqBody.EventId,
		KeepUserIds: attendeeIds,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := saveCalendarInvites(ctx.Context(), txQueries, reqBody.EventId, meta.CreatedByID, attendeeIds); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	event := repository.CalendarEvent{
		ID:          meta.ID,
		Name:        meta.Name,
		WorkspaceID: meta.WorkspaceID,
		CreatedByID: meta.CreatedByID,
	}
	currentParticipants, err := queries.GetCalendarEventParticipantsByEventIds(ctx.Context(), []uuid.UUID{reqBody.EventId})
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
	notifications.NotifyCalendarInvite(ctx.Context(), queries, event, userId, newlyAdded)
	notifications.NotifyCalendarUpdated(ctx.Context(), queries, event, userId, updateRecipients)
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
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Calendar event updated successfully")),
	)
}

func deleteCalendarEvent(ctx *fiber.Ctx) error {
	userEmail := utils.GetUserEmailFromCtx(ctx)
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	eventId := ctx.Params("eventId")
	eventIdUuid, err := utils.StringToUuid(eventId)
	if err != nil || eventIdUuid == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid event id"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	meta, err := queries.GetCalendarEventMeta(ctx.Context(), repository.GetCalendarEventMetaParams{
		ID:          eventIdUuid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown event"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !canManageCalendarEvent(ctx, meta.CreatedByID, userId) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot delete this event"))
	}

	// deleting a recurring event can remove one occurrence, the rest of the
	// series, or the whole thing
	deleteBody := contracts.DeleteCalendarEventReqBody{}
	if len(ctx.Body()) > 0 {
		if err := utils.ParseBodyAndValidate(ctx, &deleteBody); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
	}
	if (deleteBody.DeleteScope == "this" || deleteBody.DeleteScope == "future") && meta.RecurrenceRule != nil && *meta.RecurrenceRule != "" {
		occurrence, err := time.Parse(time.RFC3339, deleteBody.OccurrenceTime)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid occurrence time"))
		}
		if deleteBody.DeleteScope == "this" {
			exceptionId, err := utils.GenerateUuidV7()
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
			if err := queries.CreateCalendarEventException(ctx.Context(), repository.CreateCalendarEventExceptionParams{
				ID:             exceptionId,
				EventID:        eventIdUuid,
				OccurrenceTime: pgtype.Timestamptz{Time: occurrence, Valid: true},
				Action:         0, // skip
				CreatedByID:    userId,
			}); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
		} else {
			untilRule := withUntil(*meta.RecurrenceRule, occurrence.Add(-time.Second))
			if err := queries.UpdateCalendarEventRecurrenceRule(ctx.Context(), repository.UpdateCalendarEventRecurrenceRuleParams{
				ID:             eventIdUuid,
				WorkspaceID:    workspaceId,
				RecurrenceRule: &untilRule,
			}); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
		}
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Calendar event deleted successfully")),
		)
	}

	participants, err := queries.GetCalendarEventParticipantsByEventIds(ctx.Context(), []uuid.UUID{eventIdUuid})
	if err != nil {
		participants = nil
	}
	if err := queries.DeleteCalendarEvent(ctx.Context(), repository.DeleteCalendarEventParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	notifications.NotifyCalendarCancelled(ctx.Context(), queries, repository.CalendarEvent{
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
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Calendar event deleted successfully")),
	)
}

// respondToCalendarInvite lets an invitee accept or decline, independent of the
// event edit permission: the invite is theirs.
func respondToCalendarInvite(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := contracts.RespondCalendarInviteReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if _, err := queries.GetCalendarEventMeta(ctx.Context(), repository.GetCalendarEventMetaParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown event"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	status := int32(-1) // 0=pending, 1=accepted, -1=rejected
	if reqBody.Accepted {
		status = 1
	}
	rows, err := queries.UpdateCalendarEventInviteStatus(ctx.Context(), repository.UpdateCalendarEventInviteStatusParams{
		EventID: reqBody.EventId,
		UserID:  userId,
		Status:  status,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Invite not found"))
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Invite response saved")),
	)
}
