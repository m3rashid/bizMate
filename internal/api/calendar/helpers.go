package calendar

import (
	"bizMate/internal/api/authz"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/teambition/rrule-go"
)

// maxCalendarRange bounds a client-supplied window; the widest real view is a month grid, about six weeks.
const maxCalendarRange = 45 * 24 * time.Hour

// parseRequestedCalendarRange reads the browser's local-time window; a UTC window would drop events near midnight.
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

// requestedRangeOrFallback prefers the client's local-time window, keeping year/month/day for other consumers.
func requestedRangeOrFallback(r *http.Request, fallbackStart, fallbackEnd pgtype.Timestamptz) (pgtype.Timestamptz, pgtype.Timestamptz, error) {
	start, end, ok, err := parseRequestedCalendarRange(r.URL.Query().Get("start"), r.URL.Query().Get("end"))
	if err != nil {
		return fallbackStart, fallbackEnd, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date range"))
	}
	if !ok {
		return fallbackStart, fallbackEnd, nil
	}
	return pgtype.Timestamptz{Time: start, Valid: true}, pgtype.Timestamptz{Time: end, Valid: true}, nil
}

const create_event = "create_event"
const update_event = "update_event"
const delete_event = "delete_event"

// parseEventTimes parses the frontend's RFC3339 timestamps and requires the event to end after it starts.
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

// expandCalendarEvents materializes recurrences in-window; bad rules degrade to one row, capped loops prevent OOM.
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

// splitRecurringEvent applies a scoped change to a series: "this" stores an exception for one occurrence,
// "future" truncates the rule just before it. The caller decides what happens to the split-off occurrence.
func splitRecurringEvent(ctx context.Context, queries *repository.Queries, eventID, workspaceID, userID uuid.UUID, recurrenceRule, occurrenceTime, scope string) error {
	occurrence, err := time.Parse(time.RFC3339, occurrenceTime)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(ctx, "Invalid occurrence time"))
	}
	if scope == "this" {
		exceptionID, err := shared.GenerateUuidV7()
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		if err := queries.CreateCalendarEventException(ctx, repository.CreateCalendarEventExceptionParams{
			ID:             exceptionID,
			EventID:        eventID,
			OccurrenceTime: pgtype.Timestamptz{Time: occurrence, Valid: true},
			Action:         0,
			CreatedByID:    userID,
		}); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		return nil
	}
	untilRule := withUntil(recurrenceRule, occurrence.Add(-time.Second))
	if err := queries.UpdateCalendarEventRecurrenceRule(ctx, repository.UpdateCalendarEventRecurrenceRuleParams{
		ID:             eventID,
		WorkspaceID:    workspaceID,
		RecurrenceRule: &untilRule,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	return nil
}

// dispatchCalendarTrigger notifies workflows of a calendar change; dedupeKey makes repeats idempotent.
func dispatchCalendarTrigger(kind string, eventID, workspaceID uuid.UUID, name string, startTime, endTime pgtype.Timestamptz, attendeeIds []uuid.UUID, dedupeKey string) {
	go workflow.Dispatch(context.Background(), workspaceID, workflow.TriggerCalendarEvent, model.WorkflowTriggerConfig{
		"event":        kind,
		"event_id":     eventID.String(),
		"name":         name,
		"start_time":   startTime.Time.Format(time.RFC3339),
		"end_time":     endTime.Time.Format(time.RFC3339),
		"attendee_ids": shared.UUIDsToStrings(attendeeIds),
		"workspace_id": workspaceID.String(),
	}, dedupeKey)
}

// withUntil caps a recurrence rule just before an occurrence, splitting a series into "before" and "from here on".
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

func attachCalendarParticipants(ctx context.Context, queries *repository.Queries, events []repository.CalendarEvent) ([]contracts.CalendarEvent, error) {
	response := make([]contracts.CalendarEvent, len(events))
	eventIds := make([]uuid.UUID, 0, len(events))
	seen := make(map[uuid.UUID]struct{}, len(events))
	for i, event := range events {
		response[i] = contracts.CalendarEventFromModel(event)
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
			response[i].Participants = contracts.CalendarEventParticipantsFromRows(rows)
		}
	}
	return response, nil
}

// sendExpandedCalendarEvents expands recurring masters for the window and adds participants to every row.
func sendExpandedCalendarEvents(w http.ResponseWriter, r *http.Request, queries *repository.Queries, events []repository.CalendarEvent, startTime, endTime pgtype.Timestamptz) error {
	expanded := expandCalendarEvents(events, skippedOccurrences(r.Context(), queries, events), startTime, endTime)
	withParticipants, err := attachCalendarParticipants(r.Context(), queries, expanded)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(withParticipants, i18n.ToLocalStringCtx(r.Context(), "Calendar events fetched successfully")),
	)
	return nil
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

// workspaceMemberIds drops non-member ids so an attendee list cannot leak a private event to an outside user.
func workspaceMemberIds(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return queries.FilterUsersInWorkspace(ctx, repository.FilterUsersInWorkspaceParams{WorkspaceID: workspaceId, UserIds: ids})
}

// resolvedAttendeeIds expands role selections to their current members, then keeps only active workspace members.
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

// saveCalendarParticipants adds creator and attendees to an event; caller clears old rows first when replacing.
func saveCalendarParticipants(ctx context.Context, queries *repository.Queries, eventId, creatorId uuid.UUID, attendeeIds []uuid.UUID) error {
	for _, userId := range calendarParticipantIds(creatorId, attendeeIds) {
		if err := queries.AddCalendarEventParticipant(ctx, repository.AddCalendarEventParticipantParams{UserID: userId, EventID: eventId}); err != nil {
			return err
		}
	}
	return nil
}

// saveCalendarInvites keeps one invite per attendee; existing rows keep accepted/declined status rather than resetting.
func saveCalendarInvites(ctx context.Context, queries *repository.Queries, eventId, organizerId uuid.UUID, attendeeIds []uuid.UUID) error {
	for _, userId := range attendeeIds {
		if userId == organizerId || userId == uuid.Nil {
			continue
		}
		id, err := shared.GenerateUuidV7()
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

// canManageCalendarEvent lets the creator edit or delete; everyone else needs workspace-wide admin rights.
func canManageCalendarEvent(r *http.Request, creatorId, userId uuid.UUID) bool {
	return creatorId == userId || authz.HasPermissionRequest(r, repository.WorkspaceObjectType, repository.PermissionLevelAdmin)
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

// createBodyFromUpdate flattens an update body into the create shape; tygo cannot flatten embedded structs.
func createBodyFromUpdate(body contracts.UpdateCalendarEventReqBody) contracts.CreateCalendarEventReqBody {
	return contracts.CreateCalendarEventReqBody{
		Name:            body.Name,
		Description:     body.Description,
		StartTime:       body.StartTime,
		EndTime:         body.EndTime,
		IsPrivate:       body.IsPrivate,
		Location:        body.Location,
		IsAllDay:        body.IsAllDay,
		Color:           body.Color,
		AttendeeIDs:     body.AttendeeIDs,
		AttendeeRoleIDs: body.AttendeeRoleIDs,
		ReminderMinutes: body.ReminderMinutes,
		RecurrenceRule:  body.RecurrenceRule,
	}
}

func calendarEventParamsFromBody(workspaceId, eventId, userId uuid.UUID, body contracts.CreateCalendarEventReqBody, startTime, endTime pgtype.Timestamptz, recurrenceRule *string) repository.CreateCalendarEventParams {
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
		Location:        shared.Ternary(body.Location != "", &body.Location, (*string)(nil)),
		IsAllDay:        body.IsAllDay,
		Color:           shared.Ternary(body.Color != "", &body.Color, (*string)(nil)),
		ReminderMinutes: body.ReminderMinutes,
	}
}

func participantIds(participants []repository.GetCalendarEventParticipantsByEventIdsRow) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(participants))
	for _, participant := range participants {
		ids = append(ids, participant.UserID)
	}
	return ids
}
