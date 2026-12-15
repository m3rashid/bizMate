package calendar

import (
	"net/http"
	"sort"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// suggestions step on half hours and stop after a handful
	findTimeStep     = 30 * time.Minute
	maxFindTimeSlots = 5
	// one window is a day; anything longer is a client mistake
	maxFindTimeWindow = 36 * time.Hour
)

type timeRange struct {
	Start time.Time
	End   time.Time
}

// findFreeSlots walks the window on the step grid and returns the first slots
// that overlap no busy block.
func findFreeSlots(busy []timeRange, windowStart, windowEnd time.Time, duration time.Duration, limit int) []time.Time {
	if limit <= 0 || duration <= 0 {
		return nil
	}
	slots := []time.Time{}
	for candidate := windowStart; !candidate.Add(duration).After(windowEnd) && len(slots) < limit; candidate = candidate.Add(findTimeStep) {
		if !overlapsBusy(busy, candidate, candidate.Add(duration)) {
			slots = append(slots, candidate)
		}
	}
	return slots
}

func overlapsBusy(busy []timeRange, start, end time.Time) bool {
	for _, block := range busy {
		if block.Start.Before(end) && start.Before(block.End) {
			return true
		}
	}
	return false
}

// findCalendarTime suggests free slots across the attendees' calendars within
// the requested windows (the browser sends one per day, in the user's timezone).
func findCalendarTime(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.FindTimeReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	attendeeIds, err := workspaceMemberIds(r.Context(), queries, workspaceId, reqBody.AttendeeIDs)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if len(attendeeIds) == 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "No attendees"))
	}

	duration := time.Duration(reqBody.DurationMinutes) * time.Minute
	windows := make([]timeRange, 0, len(reqBody.Windows))
	for _, window := range reqBody.Windows {
		from, err := time.Parse(time.RFC3339, window.From)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date range"))
		}
		to, err := time.Parse(time.RFC3339, window.To)
		if err != nil || !to.After(from) || to.Sub(from) > maxFindTimeWindow {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date range"))
		}
		windows = append(windows, timeRange{Start: from, End: to})
	}

	// busy blocks per attendee; only the caller's own private events are
	// visible, everyone else contributes their public events
	busy := []timeRange{}
	for _, window := range windows {
		queryStart := pgtype.Timestamptz{Time: window.Start.Add(-24 * time.Hour), Valid: true}
		queryEnd := pgtype.Timestamptz{Time: window.End.Add(24 * time.Hour), Valid: true}
		for _, attendeeId := range attendeeIds {
			events, err := queries.GetCalendarEventsInRangeByWorkspace(r.Context(), repository.GetCalendarEventsInRangeByWorkspaceParams{
				IsPrivate:   attendeeId == userId,
				WorkspaceID: workspaceId,
				UserID:      attendeeId,
				StartTime:   queryStart,
				EndTime:     queryEnd,
			})
			if err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
			expanded := expandCalendarEvents(events, skippedOccurrences(r.Context(), queries, events), queryStart, queryEnd)
			for _, event := range expanded {
				busy = append(busy, timeRange{Start: event.StartTime.Time, End: event.EndTime.Time})
			}
		}
	}
	sort.Slice(busy, func(i, j int) bool { return busy[i].Start.Before(busy[j].Start) })

	slots := []time.Time{}
	for _, window := range windows {
		slots = append(slots, findFreeSlots(busy, window.Start, window.End, duration, maxFindTimeSlots-len(slots))...)
		if len(slots) >= maxFindTimeSlots {
			break
		}
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(slots, i18n.ToLocalStringCtx(r.Context(), "Free slots found")),
	)
	return nil
}
