package calendar

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const icsContentType = "text/calendar; charset=utf-8"
const maxImportEvents = 500

const (
	// shortcut: the feed exports a three year window, not the whole history
	feedPastWindow   = 365 * 24 * time.Hour
	feedFutureWindow = 730 * 24 * time.Hour
)

func tsOf(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// calendarFeedToken is a signed, stateless subscribe token: it carries the
// user and workspace and cannot be forged without the session secret.
func calendarFeedToken(userId, workspaceId uuid.UUID) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(userId.String() + ":" + workspaceId.String()))
	mac := hmac.New(sha256.New, []byte(utils.Env.SessionSecret))
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func parseCalendarFeedToken(token string) (uuid.UUID, uuid.UUID, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return uuid.Nil, uuid.Nil, errors.New("invalid token")
	}
	mac := hmac.New(sha256.New, []byte(utils.Env.SessionSecret))
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return uuid.Nil, uuid.Nil, errors.New("invalid token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	ids := strings.Split(string(payload), ":")
	if len(ids) != 2 {
		return uuid.Nil, uuid.Nil, errors.New("invalid token")
	}
	userId, err := uuid.Parse(ids[0])
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	workspaceId, err := uuid.Parse(ids[1])
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return userId, workspaceId, nil
}

// calendarICS renders every event the user can see in the feed window as iCal,
// with recurring events expanded and skipped occurrences removed.
func calendarICS(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID, now time.Time) (string, error) {
	startTime := tsOf(now.Add(-feedPastWindow))
	endTime := tsOf(now.Add(feedFutureWindow))

	events, err := queries.GetCalendarEventsInRangeByWorkspace(ctx, repository.GetCalendarEventsInRangeByWorkspaceParams{
		IsPrivate:   true,
		WorkspaceID: workspaceId,
		UserID:      userId,
		StartTime:   startTime,
		EndTime:     endTime,
	})
	if err != nil {
		return "", err
	}

	expanded := expandCalendarEvents(events, skippedOccurrences(ctx, queries, events), startTime, endTime)
	return buildICS(expanded), nil
}

func exportCalendarICS(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	ics, err := calendarICS(r.Context(), repository.New(pgConn), userId, workspaceId, time.Now())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	w.Header().Set("Content-Type", icsContentType)
	w.Header().Set("Content-Disposition", `attachment; filename="bizmate-calendar.ics"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(ics))
	return nil
}

func getCalendarFeedToken(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.CalendarFeedToken{Token: calendarFeedToken(userId, workspaceId)}, i18n.ToLocalStringCtx(r.Context(), "Calendar feed ready")),
	)
	return nil
}

// getCalendarFeed is public: Google Calendar and friends fetch it without a
// session, so the signed token in the path is the credential.
func getCalendarFeed(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId, err := parseCalendarFeedToken(r.PathValue("token"))
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown calendar feed"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// the token is long-lived: membership is re-checked on every fetch so a
	// removed member's old feed URL stops working
	member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil || !member {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown calendar feed"))
	}

	ics, err := calendarICS(r.Context(), queries, userId, workspaceId, time.Now())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	w.Header().Set("Content-Type", icsContentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(ics))
	return nil
}

// importedCalendarEvent is the subset of a VEVENT BizMate keeps.
type importedCalendarEvent struct {
	Name           string
	Description    string
	Location       string
	StartTime      pgtype.Timestamptz
	EndTime        pgtype.Timestamptz
	AllDay         bool
	RecurrenceRule *string
}

func importCalendarICS(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.ImportCalendarICSReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	events := parseICS(reqBody.ICS)
	if len(events) == 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "No events found in the file"))
	}
	if len(events) > maxImportEvents {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Too many events in the file"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	imported := 0
	for _, event := range events {
		id, err := utils.GenerateUuidV7()
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		isPrivate := false
		if err := createCalendarEventRow(r.Context(), txQueries, repository.CreateCalendarEventParams{
			WorkspaceID:    workspaceId,
			ID:             id,
			Name:           event.Name,
			Description:    &event.Description,
			StartTime:      event.StartTime,
			EndTime:        event.EndTime,
			IsPrivate:      &isPrivate,
			RecurrenceRule: event.RecurrenceRule,
			CreatedByID:    userId,
			Location:       utils.Ternary(event.Location != "", &event.Location, (*string)(nil)),
			IsAllDay:       event.AllDay,
		}, nil); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		imported++
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(imported, i18n.ToLocalStringCtx(r.Context(), "Calendar events imported successfully")),
	)
	return nil
}

// parseICS reads the VEVENT blocks of an iCal file; anything it does not
// understand is ignored rather than failing the whole import.
func parseICS(raw string) []importedCalendarEvent {
	events := []importedCalendarEvent{}
	var props map[string]string
	inEvent := false

	for _, line := range unfoldICSLines(raw) {
		switch strings.ToUpper(line) {
		case "BEGIN:VEVENT":
			inEvent = true
			props = map[string]string{}
		case "END:VEVENT":
			if inEvent {
				if event, ok := importedEventFromProps(props); ok {
					events = append(events, event)
				}
			}
			inEvent = false
		default:
			if !inEvent {
				continue
			}
			name, value, found := strings.Cut(line, ":")
			if !found {
				continue
			}
			props[strings.ToUpper(strings.Split(name, ";")[0])] = value
		}
	}
	return events
}

func importedEventFromProps(props map[string]string) (importedCalendarEvent, bool) {
	name := strings.TrimSpace(props["SUMMARY"])
	if name == "" {
		return importedCalendarEvent{}, false
	}
	start, allDay, ok := parseICSDate(props["DTSTART"])
	if !ok {
		return importedCalendarEvent{}, false
	}
	end, ok := endTimeFromICS(props["DTEND"], start, allDay)
	if !ok {
		return importedCalendarEvent{}, false
	}

	event := importedCalendarEvent{
		Name:        unescapeICSText(name),
		Description: unescapeICSText(props["DESCRIPTION"]),
		Location:    unescapeICSText(props["LOCATION"]),
		StartTime:   tsOf(start),
		EndTime:     tsOf(end),
		AllDay:      allDay,
	}
	// shortcut: TZID parameters are ignored, floating times are read in the
	// server's local zone
	if rule := strings.TrimSpace(props["RRULE"]); rule != "" {
		event.RecurrenceRule = &rule
	}
	return event, true
}

func endTimeFromICS(raw string, start time.Time, allDay bool) (time.Time, bool) {
	if raw == "" {
		if allDay {
			return start.Add(24*time.Hour - time.Second), true
		}
		return start.Add(time.Hour), true
	}
	end, _, ok := parseICSDate(raw)
	if !ok || !end.After(start) {
		return time.Time{}, false
	}
	if allDay {
		// DTEND of an all-day event is the exclusive next date
		end = end.Add(-time.Second)
	}
	return end, true
}

// parseICSDate accepts the three forms iCal uses: a date, a floating local
// time and a UTC time.
func parseICSDate(raw string) (time.Time, bool, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, false, false
	}
	if len(value) == 8 {
		date, err := time.ParseInLocation("20060102", value, time.Local)
		return date, true, err == nil
	}
	if strings.HasSuffix(value, "Z") {
		date, err := time.Parse("20060102T150405Z", value)
		return date, false, err == nil
	}
	date, err := time.ParseInLocation("20060102T150405", value, time.Local)
	return date, false, err == nil
}

// unfoldICSLines joins the continuation lines iCal wraps at 75 octets.
func unfoldICSLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := []string{}
	for _, line := range strings.Split(raw, "\n") {
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// buildICS renders events as one VEVENT each; recurring series arrive already
// expanded, so every occurrence gets its own stable UID.
func buildICS(events []repository.CalendarEvent) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//BizMate//Calendar//EN\r\nCALSCALE:GREGORIAN\r\nMETHOD:PUBLISH\r\n")
	stamp := time.Now().UTC().Format("20060102T150405Z")
	for _, event := range events {
		b.WriteString("BEGIN:VEVENT\r\n")
		writeICSLine(&b, "UID", event.ID.String()+"-"+event.StartTime.Time.UTC().Format("20060102T150405")+"@bizmate")
		writeICSLine(&b, "DTSTAMP", stamp)
		if event.IsAllDay {
			// all-day events are stored as instants, so their date is read in
			// the server's timezone
			writeICSLine(&b, "DTSTART;VALUE=DATE", event.StartTime.Time.In(time.Local).Format("20060102"))
			writeICSLine(&b, "DTEND;VALUE=DATE", event.EndTime.Time.In(time.Local).Add(time.Second).Format("20060102"))
		} else {
			writeICSLine(&b, "DTSTART", event.StartTime.Time.UTC().Format("20060102T150405Z"))
			writeICSLine(&b, "DTEND", event.EndTime.Time.UTC().Format("20060102T150405Z"))
		}
		writeICSLine(&b, "SUMMARY", escapeICSText(event.Name))
		if event.Description != nil && *event.Description != "" {
			writeICSLine(&b, "DESCRIPTION", escapeICSText(*event.Description))
		}
		if event.Location != nil && *event.Location != "" {
			writeICSLine(&b, "LOCATION", escapeICSText(*event.Location))
		}
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

func escapeICSText(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, ";", "\\;")
	value = strings.ReplaceAll(value, ",", "\\,")
	return strings.ReplaceAll(value, "\n", "\\n")
}

func unescapeICSText(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' || i+1 >= len(value) {
			b.WriteByte(value[i])
			continue
		}
		i++
		switch value[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		case ',', ';', '\\':
			b.WriteByte(value[i])
		default:
			b.WriteByte(value[i])
		}
	}
	return b.String()
}

// writeICSLine folds a content line at 75 octets without splitting a rune.
func writeICSLine(b *strings.Builder, name, value string) {
	line := name + ":" + value
	limit := 75
	size := 0
	for _, r := range line {
		runeSize := utf8.RuneLen(r)
		if size+runeSize > limit {
			b.WriteString("\r\n ")
			size = 0
			limit = 74 // the leading space counts
		}
		b.WriteRune(r)
		size += runeSize
	}
	b.WriteString("\r\n")
}
