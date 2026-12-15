package activity

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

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
	return nil, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
}

func parseActivityFilters(r *http.Request) (repository.ActivityFilters, error) {
	query := r.URL.Query()
	filters := repository.ActivityFilters{
		UserEmail:  query.Get("userEmail"),
		ObjectType: query.Get("objectType"),
		Code:       query.Get("code"),
		AgentID:    query.Get("agentId"),
	}

	if values, ok := query["logLevel"]; ok {
		level := repository.LogLevelInfo
		raw := ""
		if len(values) > 0 {
			raw = values[len(values)-1]
		}
		// the old QueryParser bound an empty value to the zero level
		if raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return repository.ActivityFilters{}, utils.NewError(http.StatusBadRequest)
			}
			level = repository.LogLevel(parsed)
		}
		if level < repository.LogLevelInfo || level > repository.LogLevelError {
			return repository.ActivityFilters{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid log level"))
		}
		filters.LogLevel = &level
	}

	from, err := parseActivityTime(r, query.Get("from"))
	if err != nil {
		return repository.ActivityFilters{}, err
	}
	to, err := parseActivityTime(r, query.Get("to"))
	if err != nil {
		return repository.ActivityFilters{}, err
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
	_, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceID == uuid.Nil {
		return utils.NewError(http.StatusBadRequest)
	}

	paginationRes := utils.PaginationResponse[contracts.Activity]{}
	if err := paginationRes.ParseQueryHTTP(r, 50); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
	}

	filters, err := parseActivityFilters(r)
	if err != nil {
		return err
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	logs, err := repository.PaginateWorkspaceActivity(
		r.Context(),
		mongoConn,
		repository.PaginateWorkspaceActivityParams{
			Limit:       int64(paginationRes.Limit),
			Offset:      int64(paginationRes.Page-1) * int64(paginationRes.Limit),
			WorkspaceID: workspaceID,
			Filters:     filters,
		},
	)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := repository.GetWorkspaceActivityCount(r.Context(), mongoConn, workspaceID, filters)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Workspace activity fetched successfully")))
	return nil
}

func paginateSingleUserActivity(w http.ResponseWriter, r *http.Request) error {
	_, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceID == uuid.Nil {
		return utils.NewError(http.StatusBadRequest)
	}

	userEmail := r.PathValue("email")
	if userEmail == "" {
		return utils.NewError(http.StatusBadRequest)
	}

	paginationRes := utils.PaginationResponse[contracts.Activity]{}
	if err := paginationRes.ParseQueryHTTP(r, 50); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	logs, err := repository.PaginateSingleUserActivity(
		r.Context(),
		mongoConn,
		repository.PaginateSingleUserActivityParams{
			Limit:       int64(paginationRes.Limit),
			Offset:      int64(paginationRes.Page-1) * int64(paginationRes.Limit),
			WorkspaceID: workspaceID,
			UserEmail:   userEmail,
		},
	)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := repository.GetSingleUserActivityCount(r.Context(), mongoConn, workspaceID, userEmail)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "User activity fetched successfully")))
	return nil
}

func logLevelName(level repository.LogLevel) string {
	switch level {
	case repository.LogLevelWarning:
		return "warning"
	case repository.LogLevelError:
		return "error"
	default:
		return "info"
	}
}

// activityCsvRow is one export line. Every column is user-controlled, so each
// one goes through SafeCsvCell to stop spreadsheet formula injection.
func activityCsvRow(log repository.Log) []string {
	data, _ := json.Marshal(log.Data)
	return []string{
		utils.SafeCsvCell(log.Time.Format(time.RFC3339)),
		utils.SafeCsvCell(log.UserEmail),
		utils.SafeCsvCell(logLevelName(log.LogLevel)),
		utils.SafeCsvCell(log.ObjectType),
		utils.SafeCsvCell(log.Code),
		utils.SafeCsvCell(string(data)),
	}
}

func exportWorkspaceActivity(w http.ResponseWriter, r *http.Request) error {
	_, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceID == uuid.Nil {
		return utils.NewError(http.StatusBadRequest)
	}

	filters, err := parseActivityFilters(r)
	if err != nil {
		return err
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	logs, err := repository.ExportWorkspaceActivity(r.Context(), mongoConn, workspaceID, filters, 10000)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
