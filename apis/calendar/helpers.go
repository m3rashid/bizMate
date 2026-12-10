package calendar

import (
	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/teambition/rrule-go"
)

// maxCalendarRange bounds a client-supplied window; the widest real view is a
// month grid, about six weeks.
const maxCalendarRange = 45 * 24 * time.Hour

// parseRequestedCalendarRange reads the exact window the browser shows. The
// frontend works in the user's local time, so a UTC year/month/day window
// would drop events near midnight.
func parseRequestedCalendarRange(startRaw, endRaw string) (time.Time, time.Time, bool, error) {
	if startRaw == "" || endRaw == "" {
		return time.Time{}, time.Time{}, false, nil
	}
	start, err := time.Parse(time.RFC3339, startRaw)
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	end, err := time.Parse(time.RFC3339, endRaw)
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	if !end.After(start) || end.Sub(start) > maxCalendarRange {
		return time.Time{}, time.Time{}, false, errors.New("Invalid date range")
	}
	return start, end, true, nil
}

// requestedRangeOrFallback prefers the client's local-time window and keeps
// the old year/month/day window for other API consumers.
func requestedRangeOrFallback(ctx *fiber.Ctx, fallbackStart, fallbackEnd pgtype.Timestamptz) (pgtype.Timestamptz, pgtype.Timestamptz, error) {
	start, end, ok, err := parseRequestedCalendarRange(ctx.Query("start"), ctx.Query("end"))
	if err != nil {
		return fallbackStart, fallbackEnd, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid date range"))
	}
	if !ok {
		return fallbackStart, fallbackEnd, nil
	}
	return pgtype.Timestamptz{Time: start, Valid: true}, pgtype.Timestamptz{Time: end, Valid: true}, nil
}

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

func expandCalendarEvents(events []repository.CalendarEvent, skipped map[uuid.UUID]map[int64]bool, windowStart, windowEnd pgtype.Timestamptz) []repository.CalendarEvent {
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
			// a skipped or cancelled occurrence is stored as an exception
			if skipped[event.ID][occurrenceStart.UnixNano()] {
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

// skippedOccurrences hides the occurrences a user skipped or cancelled.
func skippedOccurrences(ctx context.Context, queries *repository.Queries, events []repository.CalendarEvent) map[uuid.UUID]map[int64]bool {
	eventIds := make([]uuid.UUID, 0, len(events))
	seen := map[uuid.UUID]struct{}{}
	for _, event := range events {
		if _, ok := seen[event.ID]; ok {
			continue
		}
		seen[event.ID] = struct{}{}
		eventIds = append(eventIds, event.ID)
	}
	if len(eventIds) == 0 {
		return nil
	}

	exceptions, err := queries.GetCalendarEventExceptionsByEventIds(ctx, eventIds)
	if err != nil {
		return nil
	}
	skipped := map[uuid.UUID]map[int64]bool{}
	for _, exception := range exceptions {
		// 1 = modified, which is represented by its own event row
		if exception.Action == 1 {
			continue
		}
		if skipped[exception.EventID] == nil {
			skipped[exception.EventID] = map[int64]bool{}
		}
		skipped[exception.EventID][exception.OccurrenceTime.Time.UnixNano()] = true
	}
	return skipped
}

// withUntil closes a recurrence rule just before an occurrence, so a series
// can be split into "before" and "from here on".
func withUntil(rule string, until time.Time) string {
	parts := strings.Split(rule, ";")
	kept := make([]string, 0, len(parts)+1)
	for _, part := range parts {
		if part == "" || strings.HasPrefix(strings.ToUpper(part), "UNTIL=") {
			continue
		}
		kept = append(kept, part)
	}
	kept = append(kept, "UNTIL="+until.UTC().Format("20060102T150405Z"))
	return strings.Join(kept, ";")
}

type createCalendarEventReqBody struct {
	Name        string      `json:"name" validate:"required,min=2,max=100"`
	Description string      `json:"description" validate:"max=2000"`
	StartTime   string      `json:"start_time" validate:"required"`
	EndTime     string      `json:"end_time" validate:"required"`
	IsPrivate   *bool       `json:"is_private"`
	Location    string      `json:"location" validate:"max=255"`
	IsAllDay    bool        `json:"is_all_day"`
	Color       string      `json:"color" validate:"max=20"`
	AttendeeIDs     []uuid.UUID `json:"attendee_ids"`
	AttendeeRoleIDs []uuid.UUID `json:"attendee_role_ids"`
	// minutes before the event starts; 0 = no reminder
	ReminderMinutes int32 `json:"reminder_minutes" validate:"omitempty,min=0,max=10080"`
	// iCal-style rule, e.g. "FREQ=WEEKLY"; empty/absent = one-off event.
	// shortcut: occurrence-level exceptions (skip/modify one date) are not
	// implemented — editing or deleting acts on the whole series
	RecurrenceRule string `json:"recurrence_rule" validate:"max=500"`
}

type updateCalendarEventReqBody struct {
	createCalendarEventReqBody
	EventId uuid.UUID `json:"event_id" validate:"required"`
	// which occurrences an edit applies to; empty or "all" edits the whole series
	EditScope      string `json:"edit_scope" validate:"omitempty,oneof=this future all"`
	OccurrenceTime string `json:"occurrence_time"`
}

type deleteCalendarEventReqBody struct {
	DeleteScope    string `json:"delete_scope" validate:"omitempty,oneof=this future all"`
	OccurrenceTime string `json:"occurrence_time"`
}

type findTimeWindow struct {
	From string `json:"from" validate:"required"`
	To   string `json:"to" validate:"required"`
}

type findTimeReqBody struct {
	AttendeeIDs     []uuid.UUID      `json:"attendee_ids" validate:"required,min=1,max=50"`
	DurationMinutes int              `json:"duration_minutes" validate:"required,min=15,max=480"`
	Windows         []findTimeWindow `json:"windows" validate:"required,min=1,max=31"`
}

type respondCalendarInviteReqBody struct {
	EventId  uuid.UUID `json:"event_id" validate:"required"`
	Accepted bool      `json:"accepted"`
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

// calendarEventResponse is an event row plus the people on it, so the UI can
// describe a meeting without one request per event.
type calendarEventResponse struct {
	repository.CalendarEvent
	Participants []repository.GetCalendarEventParticipantsByEventIdsRow `json:"participants"`
}

func attachCalendarParticipants(ctx context.Context, queries *repository.Queries, events []repository.CalendarEvent) ([]calendarEventResponse, error) {
	response := make([]calendarEventResponse, len(events))
	eventIds := make([]uuid.UUID, 0, len(events))
	seen := make(map[uuid.UUID]struct{}, len(events))
	for i, event := range events {
		response[i] = calendarEventResponse{
			CalendarEvent: event,
			Participants:  []repository.GetCalendarEventParticipantsByEventIdsRow{},
		}
		if _, ok := seen[event.ID]; ok {
			continue
		}
		seen[event.ID] = struct{}{}
		eventIds = append(eventIds, event.ID)
	}

	if len(eventIds) == 0 {
		return response, nil
	}

	participants, err := queries.GetCalendarEventParticipantsByEventIds(ctx, eventIds)
	if err != nil {
		return nil, err
	}
	byEvent := make(map[uuid.UUID][]repository.GetCalendarEventParticipantsByEventIdsRow, len(eventIds))
	for _, participant := range participants {
		byEvent[participant.EventID] = append(byEvent[participant.EventID], participant)
	}
	for i := range response {
		if rows, ok := byEvent[response[i].ID]; ok {
			response[i].Participants = rows
		}
	}
	return response, nil
}

// sendExpandedCalendarEvents expands recurring masters for the window and adds
// participants to every row.
func sendExpandedCalendarEvents(ctx *fiber.Ctx, queries *repository.Queries, events []repository.CalendarEvent, startTime, endTime pgtype.Timestamptz) error {
	expanded := expandCalendarEvents(events, skippedOccurrences(ctx.Context(), queries, events), startTime, endTime)
	withParticipants, err := attachCalendarParticipants(ctx.Context(), queries, expanded)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(withParticipants, i18n.ToLocalString(ctx, "Calendar events fetched successfully")),
	)
}

// calendarParticipantIds is the creator plus every distinct attendee.
func calendarParticipantIds(creatorId uuid.UUID, attendeeIds []uuid.UUID) []uuid.UUID {
	ids := []uuid.UUID{creatorId}
	seen := map[uuid.UUID]struct{}{creatorId: {}}
	for _, id := range attendeeIds {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

// workspaceMemberIds drops ids that are not active members of the workspace, so
// an attendee list cannot leak a private event to an outside user.
func workspaceMemberIds(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return queries.FilterUsersInWorkspace(ctx, repository.FilterUsersInWorkspaceParams{WorkspaceID: workspaceId, UserIds: ids})
}

// resolvedAttendeeIds expands role selections to their current members, then
// keeps only active workspace members.
func resolvedAttendeeIds(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, attendeeIds, roleIds []uuid.UUID) ([]uuid.UUID, error) {
	ids := append([]uuid.UUID{}, attendeeIds...)
	if len(roleIds) > 0 {
		roleUserIds, err := queries.GetUserIdsByRoleIds(ctx, repository.GetUserIdsByRoleIdsParams{
			WorkspaceID: workspaceId,
			RoleIds:     roleIds,
		})
		if err != nil {
			return nil, err
		}
		ids = append(ids, roleUserIds...)
	}
	return workspaceMemberIds(ctx, queries, workspaceId, ids)
}

// saveCalendarParticipants adds the creator and attendees to an event; the
// caller clears old rows first when replacing them.
func saveCalendarParticipants(ctx context.Context, queries *repository.Queries, eventId, creatorId uuid.UUID, attendeeIds []uuid.UUID) error {
	for _, userId := range calendarParticipantIds(creatorId, attendeeIds) {
		if err := queries.AddCalendarEventParticipant(ctx, repository.AddCalendarEventParticipantParams{UserID: userId, EventID: eventId}); err != nil {
			return err
		}
	}
	return nil
}

// saveCalendarInvites keeps one invite per attendee; an existing row keeps its
// accepted/declined status instead of resetting to pending.
func saveCalendarInvites(ctx context.Context, queries *repository.Queries, eventId, organizerId uuid.UUID, attendeeIds []uuid.UUID) error {
	for _, userId := range attendeeIds {
		if userId == organizerId || userId == uuid.Nil {
			continue
		}
		id, err := utils.GenerateUuidV7()
		if err != nil {
			return err
		}
		if err := queries.EnsureCalendarEventInvite(ctx, repository.EnsureCalendarEventInviteParams{
			ID:          id,
			EventID:     eventId,
			UserID:      userId,
			CreatedByID: organizerId,
		}); err != nil {
			return err
		}
	}
	return nil
}

// canManageCalendarEvent lets the event creator edit or delete it; everyone
// else needs workspace-wide admin rights.
func canManageCalendarEvent(ctx *fiber.Ctx, creatorId, userId uuid.UUID) bool {
	return creatorId == userId || permissions.HasPermission(ctx, repository.WorkspaceObjectType, repository.PermissionLevelAdmin)
}

// createCalendarEventRow inserts an event with its participants and invites.
func createCalendarEventRow(ctx context.Context, queries *repository.Queries, event repository.CreateCalendarEventParams, attendeeIds []uuid.UUID) error {
	if err := queries.CreateCalendarEvent(ctx, event); err != nil {
		return err
	}
	if err := saveCalendarParticipants(ctx, queries, event.ID, event.CreatedByID, attendeeIds); err != nil {
		return err
	}
	return saveCalendarInvites(ctx, queries, event.ID, event.CreatedByID, attendeeIds)
}

// calendarEventParamsFromBody maps the shared request fields onto an insert.
func calendarEventParamsFromBody(workspaceId, eventId, userId uuid.UUID, body createCalendarEventReqBody, startTime, endTime pgtype.Timestamptz, recurrenceRule *string) repository.CreateCalendarEventParams {
	return repository.CreateCalendarEventParams{
		WorkspaceID:     workspaceId,
		ID:              eventId,
		Name:            body.Name,
		Description:     &body.Description,
		StartTime:       startTime,
		EndTime:         endTime,
		IsPrivate:       body.IsPrivate,
		RecurrenceRule:  recurrenceRule,
		CreatedByID:     userId,
		Location:        utils.Ternary(body.Location != "", &body.Location, (*string)(nil)),
		IsAllDay:        body.IsAllDay,
		Color:           utils.Ternary(body.Color != "", &body.Color, (*string)(nil)),
		ReminderMinutes: body.ReminderMinutes,
	}
}

// participantIds flattens participant rows to user ids.
func participantIds(participants []repository.GetCalendarEventParticipantsByEventIdsRow) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(participants))
	for _, participant := range participants {
		ids = append(ids, participant.UserID)
	}
	return ids
}
