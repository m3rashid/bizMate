package activity

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"

	"github.com/google/uuid"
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

func parseActivityFilters(r *http.Request) (mongostore.ActivityFilters, error) {
	query := r.URL.Query()
	filters := mongostore.ActivityFilters{
		UserEmail:  query.Get("userEmail"),
		ObjectType: query.Get("objectType"),
		Code:       query.Get("code"),
		AgentID:    query.Get("agentId"),
	}

	if values, ok := query["logLevel"]; ok {
		level := mongostore.LogLevelInfo
		raw := ""
		if len(values) > 0 {
			raw = values[len(values)-1]
		}
		// the old QueryParser bound an empty value to the zero level
		if raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return mongostore.ActivityFilters{}, httpx.NewError(http.StatusBadRequest)
			}
			level = mongostore.LogLevel(parsed)
		}
		if level < mongostore.LogLevelInfo || level > mongostore.LogLevelError {
			return mongostore.ActivityFilters{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid log level"))
		}
		filters.LogLevel = &level
	}

	from, err := parseActivityTime(r, query.Get("from"))
	if err != nil {
		return mongostore.ActivityFilters{}, err
	}
	to, err := parseActivityTime(r, query.Get("to"))
	if err != nil {
		return mongostore.ActivityFilters{}, err
	}
	if to != nil && query.Get("to") == to.Format("2006-01-02") {
		endOfDay := to.Add(24*time.Hour - time.Nanosecond)
		to = &endOfDay
	}
	filters.From = from
	filters.To = to
	return filters, nil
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

	mongoConn, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	logs, err := mongostore.PaginateWorkspaceActivity(
		r.Context(),
		mongoConn,
		mongostore.PaginateWorkspaceActivityParams{
			Limit:       int64(paginationRes.Limit),
			Offset:      int64(paginationRes.Page-1) * int64(paginationRes.Limit),
			WorkspaceID: workspaceID,
			Filters:     filters,
		},
	)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := mongostore.GetWorkspaceActivityCount(r.Context(), mongoConn, workspaceID, filters)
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

	mongoConn, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	logs, err := mongostore.PaginateSingleUserActivity(
		r.Context(),
		mongoConn,
		mongostore.PaginateSingleUserActivityParams{
			Limit:       int64(paginationRes.Limit),
			Offset:      int64(paginationRes.Page-1) * int64(paginationRes.Limit),
			WorkspaceID: workspaceID,
			UserEmail:   userEmail,
		},
	)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := mongostore.GetSingleUserActivityCount(r.Context(), mongoConn, workspaceID, userEmail)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "User activity fetched successfully")))
	return nil
}

func logLevelName(level mongostore.LogLevel) string {
	switch level {
	case mongostore.LogLevelWarning:
		return "warning"
	case mongostore.LogLevelError:
		return "error"
	default:
		return "info"
	}
}

// activityCsvRow is one export line; user-controlled columns go through SafeCsvCell to stop formula injection.
func activityCsvRow(log mongostore.Log) []string {
	data, _ := json.Marshal(log.Data)
	return []string{
		httpx.SafeCsvCell(log.Time.Format(time.RFC3339)),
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

	mongoConn, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	logs, err := mongostore.ExportWorkspaceActivity(r.Context(), mongoConn, workspaceID, filters, 10000)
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
