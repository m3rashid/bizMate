package agents

import (
	"errors"

	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/credits"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type accountUsageView struct {
	Limit     float64 `json:"limit"`
	Reserved  float64 `json:"reserved"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
}

func toAccountUsage(account repository.CreditAccount) accountUsageView {
	remaining := account.Limit - account.Reserved - account.Used
	if remaining < 0 {
		remaining = 0
	}
	return accountUsageView{Limit: account.Limit, Reserved: account.Reserved, Used: account.Used, Remaining: remaining}
}

func updateAllowance(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	var req struct {
		UserID string  `json:"user_id"`
		Limit  float64 `json:"limit"`
	}
	if err := ctx.BodyParser(&req); err != nil || req.Limit < 0 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	targetUserID, err := utils.StringToUuid(req.UserID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid user ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

	if _, err := queries.UpsertUserAllowance(ctx.Context(), repository.UpsertUserAllowanceParams{
		WorkspaceID: workspaceId,
		UserID:      targetUserID,
		PeriodStart: period,
		Limit:       req.Limit,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.UpdateAllowanceAccountLimit(ctx.Context(), repository.UpdateAllowanceAccountLimitParams{
		WorkspaceID: workspaceId,
		UserID:      pgtype.UUID{Bytes: targetUserID, Valid: true},
		Limit:       req.Limit,
		PeriodStart: period,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(fiber.Map{"user_id": targetUserID, "limit": req.Limit}, i18n.ToLocalString(ctx, "Allowance updated successfully")),
	)
}

func getUsage(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

	pool := repository.CreditAccount{}
	if row, err := queries.GetPoolAccount(ctx.Context(), repository.GetPoolAccountParams{WorkspaceID: workspaceId, PeriodStart: period}); err == nil {
		pool = row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	allowance := repository.CreditAccount{}
	if row, err := queries.GetAllowanceAccount(ctx.Context(), repository.GetAllowanceAccountParams{
		WorkspaceID: workspaceId,
		UserID:      pgtype.UUID{Bytes: userId, Valid: true},
		PeriodStart: period,
	}); err == nil {
		allowance = row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	background := repository.CreditAccount{}
	if row, err := queries.GetBackgroundAccount(ctx.Context(), repository.GetBackgroundAccountParams{WorkspaceID: workspaceId, PeriodStart: period}); err == nil {
		background = row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	response := map[string]interface{}{
		"period_start": period.Time.Format("2006-01-02"),
		"pool":         toAccountUsage(pool),
		"my_allowance": toAccountUsage(allowance),
		"background":   toAccountUsage(background),
	}

	// admins see every member's allowance and the per-agent breakdown
	if permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		users, err := queries.ListAllowanceAccountsForWorkspace(ctx.Context(), repository.ListAllowanceAccountsForWorkspaceParams{
			WorkspaceID: workspaceId,
			PeriodStart: period,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if users == nil {
			users = []repository.ListAllowanceAccountsForWorkspaceRow{}
		}
		response["users"] = users

		agents, err := queries.ListAgentUsageForWorkspace(ctx.Context(), repository.ListAgentUsageForWorkspaceParams{
			WorkspaceID: workspaceId,
			PeriodStart: period,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if agents == nil {
			agents = []repository.ListAgentUsageForWorkspaceRow{}
		}
		response["agents"] = agents
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(response, i18n.ToLocalString(ctx, "Agent usage fetched successfully")),
	)
}
