package calendar

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

	reqBody := createCalendarEventReqBody{}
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
	attendeeIds, err := workspaceMemberIds(ctx.Context(), queries, workspaceId, reqBody.AttendeeIDs)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)
	if err := txQueries.CreateCalendarEvent(ctx.Context(), repository.CreateCalendarEventParams{
		WorkspaceID: workspaceId,
		ID:          id,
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
		CreatedByID: userId,
		Location:    utils.Ternary(reqBody.Location != "", &reqBody.Location, (*string)(nil)),
		IsAllDay:    reqBody.IsAllDay,
		Color:       utils.Ternary(reqBody.Color != "", &reqBody.Color, (*string)(nil)),
	}); err != nil {
		go utils.LogError(
			create_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// the creator is always a participant: without this row the range query
	// hides private events even from the user who created them
	if err := saveCalendarParticipants(ctx.Context(), txQueries, id, userId, attendeeIds); err != nil {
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

	reqBody := updateCalendarEventReqBody{}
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
	attendeeIds, err := workspaceMemberIds(ctx.Context(), queries, workspaceId, reqBody.AttendeeIDs)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	creatorId, err := txQueries.GetCalendarEventCreator(ctx.Context(), repository.GetCalendarEventCreatorParams{
		ID:          reqBody.EventId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown event"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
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
		Location: utils.Ternary(reqBody.Location != "", &reqBody.Location, (*string)(nil)),
		IsAllDay: reqBody.IsAllDay,
		Color:    utils.Ternary(reqBody.Color != "", &reqBody.Color, (*string)(nil)),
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
	if err := saveCalendarParticipants(ctx.Context(), txQueries, reqBody.EventId, userId, append(attendeeIds, creatorId)); err != nil {
		go utils.LogError(
			update_event,
			userEmail,
			workspaceId,
			repository.CalendarEventObjectType,
			repository.LogData{"error": err.Error(), "event_id": reqBody.EventId.String()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(
		update_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"event_id": reqBody.EventId.String(), "name": reqBody.Name},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Calendar event updated successfully")),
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

	go utils.LogInfo(
		delete_event,
		userEmail,
		workspaceId,
		repository.CalendarEventObjectType,
		repository.LogData{"event_id": eventId},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Calendar event deleted successfully")),
	)
}
