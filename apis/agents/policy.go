package agents

import (
	"encoding/json"
	"errors"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var validExternalPolicies = map[string]bool{
	"closed":    true,
	"allowlist": true,
	"open":      true,
}

func defaultPolicyResponse(workspaceId uuid.UUID) contracts.WorkspaceAgentPolicy {
	return contracts.WorkspaceAgentPolicy{
		WorkspaceID:          workspaceId,
		Enabled:              false,
		ExternalPolicy:       "allowlist",
		ForbiddenObjectTypes: json.RawMessage("[]"),
		ApprovalFloor:        json.RawMessage("[]"),
		PoolLimit:            0,
		PeriodStart:          firstOfMonth().Format("2006-01-02"),
	}
}

func firstOfMonth() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func getWorkspacePolicy(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	row, err := queries.GetWorkspaceAgentPolicy(ctx.Context(), workspaceId)
	if errors.Is(err, pgx.ErrNoRows) {
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(defaultPolicyResponse(workspaceId), i18n.ToLocalString(ctx, "Agent policy fetched successfully")),
		)
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.WorkspaceAgentPolicyFromModel(row), i18n.ToLocalString(ctx, "Agent policy fetched successfully")),
	)
}

type updateWorkspacePolicyRequest struct {
	Enabled              bool     `json:"enabled"`
	ExternalPolicy       string   `json:"external_policy"`
	ForbiddenObjectTypes []string `json:"forbidden_object_types"`
	ApprovalFloor        []string `json:"approval_floor"`
	PoolLimit            float64  `json:"pool_limit"`
	BackgroundEnabled    bool     `json:"background_enabled"`
	BackgroundLimit      float64  `json:"background_limit"`
}

func updateWorkspacePolicy(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	var req updateWorkspacePolicyRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	if req.ExternalPolicy == "" {
		req.ExternalPolicy = "allowlist"
	}
	if !validExternalPolicies[req.ExternalPolicy] {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid external connections policy"))
	}
	if req.PoolLimit < 0 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Credit pool cannot be negative"))
	}
	for _, objectType := range req.ForbiddenObjectTypes {
		if !knownObjectTypes[objectType] {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown object type"))
		}
	}
	for _, objectType := range req.ApprovalFloor {
		if !knownObjectTypes[objectType] {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown object type"))
		}
	}

	// the billing period is system-owned: the first of the month in UTC
	periodStart := firstOfMonth()

	forbidden, err := json.Marshal(append([]string{}, req.ForbiddenObjectTypes...))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	floor, err := json.Marshal(append([]string{}, req.ApprovalFloor...))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	backgroundLimit, err := numericFromFloat(req.BackgroundLimit)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}

	row, err := queries.UpsertWorkspaceAgentPolicy(ctx.Context(), repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID:          workspaceId,
		Enabled:              req.Enabled,
		ExternalPolicy:       req.ExternalPolicy,
		ForbiddenObjectTypes: forbidden,
		ApprovalFloor:        floor,
		PoolLimit:            req.PoolLimit,
		PeriodStart:          pgtype.Date{Time: periodStart, Valid: true},
		BackgroundEnabled:    req.BackgroundEnabled,
		BackgroundLimit:      backgroundLimit,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// existing accounts for the period must see the new pool limit immediately
	period := pgtype.Date{Time: firstOfMonth(), Valid: true}
	for _, kind := range []string{"pool", "background"} {
		limit := req.PoolLimit
		if kind == "background" {
			limit = req.BackgroundLimit
		}
		_ = queries.UpdateWorkspaceAccountLimit(ctx.Context(), repository.UpdateWorkspaceAccountLimitParams{
			WorkspaceID: workspaceId,
			Kind:        kind,
			Limit:       limit,
			PeriodStart: period,
		})
	}

	go utils.LogInfo(repository.AgentEventPolicyUpdated, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"enabled": req.Enabled,
	})

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.WorkspaceAgentPolicyFromModel(row), i18n.ToLocalString(ctx, "Agent policy updated successfully")),
	)
}
