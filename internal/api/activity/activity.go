package activity

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func parseActivityTime(r *http.Request, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return &parsed, nil
		}
	}
	return nil, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
}

// activityFilters is the transport-level filter set; each query builder flattens it into sqlc params.
type activityFilters struct {
	UserEmail  string
	ObjectType string
	LogLevel   *int16
	Code       string
	Codes      []string
	AgentID    string
	From       *time.Time
	To         *time.Time
}

func parseActivityFilters(r *http.Request) (activityFilters, error) {
	query := r.URL.Query()
	filters := activityFilters{
		UserEmail:  query.Get("userEmail"),
		ObjectType: query.Get("objectType"),
		Code:       query.Get("code"),
		AgentID:    query.Get("agentId"),
	}

	if values, ok := query["logLevel"]; ok {
		level := jobs.LogLevelInfo
		raw := ""
		if len(values) > 0 {
			raw = values[len(values)-1]
		}
		// the old QueryParser bound an empty value to the zero level
		if raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return activityFilters{}, httpx.NewError(http.StatusBadRequest)
			}
			level = int16(parsed)
		}
		if level < jobs.LogLevelInfo || level > jobs.LogLevelError {
			return activityFilters{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid log level"))
		}
		filters.LogLevel = &level
	}

	from, err := parseActivityTime(r, query.Get("from"))
	if err != nil {
		return activityFilters{}, err
	}
	to, err := parseActivityTime(r, query.Get("to"))
	if err != nil {
		return activityFilters{}, err
	}
	if to != nil && query.Get("to") == to.Format("2006-01-02") {
		endOfDay := to.Add(24*time.Hour - time.Nanosecond)
		to = &endOfDay
	}
	filters.From = from
	filters.To = to
	return filters, nil
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func optionalTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func (f activityFilters) logLevel() *int32 {
	if f.LogLevel == nil {
		return nil
	}
	level := int32(*f.LogLevel)
	return &level
}

// codes keeps the old precedence: one exact code wins over the allowed set.
func (f activityFilters) codes() []string {
	if f.Code != "" {
		return nil
	}
	return f.Codes
}

func (f activityFilters) workspaceListParams(workspaceID uuid.UUID, limit, offset int32) repository.ListWorkspaceActivityParams {
	return repository.ListWorkspaceActivityParams{
		WorkspaceID: workspaceID,
		UserEmail:   optionalString(f.UserEmail),
		ObjectType:  optionalString(f.ObjectType),
		LogLevel:    f.logLevel(),
		Code:        optionalString(f.Code),
		Codes:       f.codes(),
		AgentID:     optionalString(f.AgentID),
		FromTime:    optionalTimestamptz(f.From),
		ToTime:      optionalTimestamptz(f.To),
		PageLimit:   limit,
		PageOffset:  offset,
	}
}

func (f activityFilters) workspaceCountParams(workspaceID uuid.UUID) repository.CountWorkspaceActivityParams {
	return repository.CountWorkspaceActivityParams{
		WorkspaceID: workspaceID,
		UserEmail:   optionalString(f.UserEmail),
		ObjectType:  optionalString(f.ObjectType),
		LogLevel:    f.logLevel(),
		Code:        optionalString(f.Code),
		Codes:       f.codes(),
		AgentID:     optionalString(f.AgentID),
		FromTime:    optionalTimestamptz(f.From),
		ToTime:      optionalTimestamptz(f.To),
	}
}

func (f activityFilters) workspaceExportParams(workspaceID uuid.UUID, limit int32) repository.ExportWorkspaceActivityParams {
	return repository.ExportWorkspaceActivityParams{
		WorkspaceID: workspaceID,
		UserEmail:   optionalString(f.UserEmail),
		ObjectType:  optionalString(f.ObjectType),
		LogLevel:    f.logLevel(),
		Code:        optionalString(f.Code),
		Codes:       f.codes(),
		AgentID:     optionalString(f.AgentID),
		FromTime:    optionalTimestamptz(f.From),
		ToTime:      optionalTimestamptz(f.To),
		PageLimit:   limit,
	}
}

func (f activityFilters) userListParams(userEmail string, limit, offset int32) repository.ListUserActivityParams {
	return repository.ListUserActivityParams{
		UserEmail:  userEmail,
		ObjectType: optionalString(f.ObjectType),
		LogLevel:   f.logLevel(),
		Code:       optionalString(f.Code),
		Codes:      f.codes(),
		AgentID:    optionalString(f.AgentID),
		FromTime:   optionalTimestamptz(f.From),
		ToTime:     optionalTimestamptz(f.To),
		PageLimit:  limit,
		PageOffset: offset,
	}
}

func (f activityFilters) userCountParams(userEmail string) repository.CountUserActivityParams {
	return repository.CountUserActivityParams{
		UserEmail:  userEmail,
		ObjectType: optionalString(f.ObjectType),
		LogLevel:   f.logLevel(),
		Code:       optionalString(f.Code),
		Codes:      f.codes(),
		AgentID:    optionalString(f.AgentID),
		FromTime:   optionalTimestamptz(f.From),
		ToTime:     optionalTimestamptz(f.To),
	}
}

func paginateWorkspaceActivity(w http.ResponseWriter, r *http.Request) error {
	_, workspaceID := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	paginationRes := httpx.PaginationResponse[contracts.Activity]{}
	paginationRes.ParseQueryHTTP(r, 50)

	filters, err := parseActivityFilters(r)
	if err != nil {
		return err
	}

	queries := httpx.QueriesFromContext(r.Context())
	logs, err := queries.ListWorkspaceActivity(r.Context(), filters.workspaceListParams(
		workspaceID,
		int32(paginationRes.Limit),
		int32((paginationRes.Page-1)*paginationRes.Limit),
	))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := queries.CountWorkspaceActivity(r.Context(), filters.workspaceCountParams(workspaceID))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Workspace activity fetched successfully")))
	return nil
}

func paginateSingleUserActivity(w http.ResponseWriter, r *http.Request) error {
	_, workspaceID := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	userEmail := r.PathValue("email")
	if userEmail == "" {
		return httpx.NewError(http.StatusBadRequest)
	}

	paginationRes := httpx.PaginationResponse[contracts.Activity]{}
	paginationRes.ParseQueryHTTP(r, 50)

	queries := httpx.QueriesFromContext(r.Context())
	logs, err := queries.ListSingleUserActivity(r.Context(), repository.ListSingleUserActivityParams{
		WorkspaceID: workspaceID,
		UserEmail:   userEmail,
		Limit:       int32(paginationRes.Limit),
		Offset:      int32((paginationRes.Page - 1) * paginationRes.Limit),
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := queries.CountSingleUserActivity(r.Context(), repository.CountSingleUserActivityParams{WorkspaceID: workspaceID, UserEmail: userEmail})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "User activity fetched successfully")))
	return nil
}

func logLevelName(level int16) string {
	switch level {
	case jobs.LogLevelWarning:
		return "warning"
	case jobs.LogLevelError:
		return "error"
	default:
		return "info"
	}
}

// activityCsvRow is one export line; user-controlled columns go through SafeCsvCell to stop formula injection.
func activityCsvRow(log repository.ActivityLog) []string {
	data, _ := json.Marshal(log.Data)
	return []string{
		httpx.SafeCsvCell(log.Time.Time.Format(time.RFC3339)),
		httpx.SafeCsvCell(log.UserEmail),
		httpx.SafeCsvCell(logLevelName(log.LogLevel)),
		httpx.SafeCsvCell(log.ObjectType),
		httpx.SafeCsvCell(log.Code),
		httpx.SafeCsvCell(string(data)),
	}
}

func exportWorkspaceActivity(w http.ResponseWriter, r *http.Request) error {
	_, workspaceID := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	filters, err := parseActivityFilters(r)
	if err != nil {
		return err
	}

	logs, err := httpx.QueriesFromContext(r.Context()).ExportWorkspaceActivity(r.Context(), filters.workspaceExportParams(workspaceID, 10000))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	_ = writer.Write([]string{"time", "user", "level", "objectType", "code", "data"})
	for _, log := range logs {
		_ = writer.Write(activityCsvRow(log))
	}
	writer.Flush()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="activity.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buffer.Bytes())
	return nil
}
