package activity

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"time"

	"bizMate/i18n"
	"bizMate/contracts"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type activityFilterQuery struct {
	UserEmail  string `query:"userEmail"`
	ObjectType string `query:"objectType"`
	LogLevel   *int   `query:"logLevel"`
	Code       string `query:"code"`
	AgentID    string `query:"agentId"`
	From       string `query:"from"`
	To         string `query:"to"`
}

func parseActivityTime(ctx *fiber.Ctx, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return &parsed, nil
		}
	}
	return nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid date, use RFC3339 or YYYY-MM-DD"))
}

func parseActivityFilters(ctx *fiber.Ctx) (repository.ActivityFilters, error) {
	query := activityFilterQuery{}
	if err := ctx.QueryParser(&query); err != nil {
		return repository.ActivityFilters{}, fiber.NewError(fiber.StatusBadRequest)
	}

	filters := repository.ActivityFilters{UserEmail: query.UserEmail, ObjectType: query.ObjectType, Code: query.Code, AgentID: query.AgentID}
	if query.LogLevel != nil {
		level := repository.LogLevel(*query.LogLevel)
		if level < repository.LogLevelInfo || level > repository.LogLevelError {
			return repository.ActivityFilters{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid log level"))
		}
		filters.LogLevel = &level
	}

	from, err := parseActivityTime(ctx, query.From)
	if err != nil {
		return repository.ActivityFilters{}, err
	}
	to, err := parseActivityTime(ctx, query.To)
	if err != nil {
		return repository.ActivityFilters{}, err
	}
	if to != nil && query.To == to.Format("2006-01-02") {
		endOfDay := to.Add(24*time.Hour - time.Nanosecond)
		to = &endOfDay
	}
	filters.From = from
	filters.To = to
	return filters, nil
}

func paginateWorkspaceActivity(ctx *fiber.Ctx) error {
	_, workspaceid := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceid == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	paginationRes := utils.PaginationResponse[contracts.Activity]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	filters, err := parseActivityFilters(ctx)
	if err != nil {
		return err
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	logs, err := repository.PaginateWorkspaceActivity(
		ctx.Context(),
		mongoConn,
		repository.PaginateWorkspaceActivityParams{
			Limit:       int64(paginationRes.Limit),
			Offset:      int64(paginationRes.CurrentPage-1) * int64(paginationRes.Limit),
			WorkspaceID: workspaceid,
			Filters:     filters,
		},
	)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := repository.GetWorkspaceActivityCount(ctx.Context(), mongoConn, workspaceid, filters)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Workspace activity fetched successfully")),
	)
}

func paginateSingleUserActivity(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	userEmail := ctx.Params("email")
	if userEmail == "" {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	paginationRes := utils.PaginationResponse[contracts.Activity]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	logs, err := repository.PaginateSingleUserActivity(
		ctx.Context(),
		mongoConn,
		repository.PaginateSingleUserActivityParams{
			Limit:       int64(paginationRes.Limit),
			Offset:      int64(paginationRes.CurrentPage-1) * int64(paginationRes.Limit),
			WorkspaceID: workspaceId,
			UserEmail:   userEmail,
		},
	)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.ActivitiesFromLogs(logs)
	logsCount, err := repository.GetSingleUserActivityCount(ctx.Context(), mongoConn, workspaceId, userEmail)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.TotalDocs = logsCount
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "User activity fetched successfully")),
	)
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

func exportWorkspaceActivity(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	filters, err := parseActivityFilters(ctx)
	if err != nil {
		return err
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	logs, err := repository.ExportWorkspaceActivity(ctx.Context(), mongoConn, workspaceId, filters, 10000)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	_ = writer.Write([]string{"time", "user", "level", "objectType", "code", "data"})
	for _, log := range logs {
		_ = writer.Write(activityCsvRow(log))
	}
	writer.Flush()

	ctx.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	ctx.Set(fiber.HeaderContentDisposition, `attachment; filename="activity.csv"`)
	return ctx.Send(buffer.Bytes())
}
