package agents

import (
	"strings"
	"time"

	agentdomain "bizMate/agents"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
)

type createScheduleRequest struct {
	Prompt   string `json:"prompt"`
	Schedule string `json:"schedule"`
	Timezone string `json:"timezone"`
}

func createAgentSchedule(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}

	var req createScheduleRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || len(prompt) > 4000 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Prompt must be between 1 and 4000 characters"))
	}
	timezone := strings.TrimSpace(req.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid timezone"))
	}
	next, err := agentdomain.ParseSchedule(req.Schedule, time.Now().In(location))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid schedule. Use 'every 30m', 'every 2h' or 'daily 09:00'."))
	}

	scheduleId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	schedule, err := queries.CreateAgentSchedule(ctx.Context(), repository.CreateAgentScheduleParams{
		ID:          scheduleId,
		WorkspaceID: agent.WorkspaceID,
		AgentID:     agent.ID,
		Prompt:      prompt,
		Schedule:    strings.TrimSpace(req.Schedule),
		Timezone:    timezone,
		NextRunAt:   pgtype.Timestamptz{Time: next, Valid: true},
		CreatedByID: agent.OwnerID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(
		utils.SendResponse(contracts.AgentScheduleFromModel(schedule), i18n.ToLocalString(ctx, "Schedule created successfully")),
	)
}

func listAgentSchedules(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}

	schedules, err := queries.ListAgentSchedulesForAgent(ctx.Context(), agent.ID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.AgentSchedulesFromModels(schedules), i18n.ToLocalString(ctx, "Schedules fetched successfully")),
	)
}

func deleteAgentSchedule(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}
	scheduleId, err := utils.StringToUuid(ctx.Params("scheduleId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid schedule ID"))
	}

	if err := queries.DeleteAgentSchedule(ctx.Context(), repository.DeleteAgentScheduleParams{ID: scheduleId, AgentID: agent.ID}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Schedule deleted successfully")),
	)
}
