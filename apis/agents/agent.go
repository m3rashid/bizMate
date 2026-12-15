package agents

import (
	"errors"
	"fmt"
	"strings"

	"bizMate/apis/permissions"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type createAgentRequest struct {
	Name           string            `json:"name"`
	Avatar         string            `json:"avatar"`
	ApprovalPolicy string            `json:"approval_policy"`
	Scopes         []agentScopeInput `json:"scopes"`
}

func createAgent(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	var req createAgentRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Agent name must be between 1 and 80 characters"))
	}

	approvalPolicy, err := normalizeApprovalPolicy(req.ApprovalPolicy)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid approval policy"))
	}

	requested, err := requestedPermissions(req.Scopes, userId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, err.Error()))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	policy, err := queries.GetWorkspaceAgentPolicy(ctx.Context(), workspaceId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "Agents are not enabled in this workspace"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	ownerPermissions, err := permissionservice.GetUserPermissions(ctx.Context(), userId, workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !permissionservice.CanGrantPermissions(ownerPermissions, requested) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot grant permissions you do not hold"))
	}

	agentId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	created, err := txQueries.CreateAgent(ctx.Context(), repository.CreateAgentParams{
		ID:             agentId,
		WorkspaceID:    workspaceId,
		OwnerID:        userId,
		Kind:           "builtin",
		Name:           name,
		Avatar:         req.Avatar,
		ApprovalPolicy: approvalPolicy,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "You already have an agent in this workspace"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	for _, scope := range requested {
		if err := txQueries.AddAgentScope(ctx.Context(), repository.AddAgentScopeParams{
			AgentID:    created.ID,
			ObjectType: string(scope.ObjectType),
			Level:      int32(scope.Level),
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventCreated, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": created.ID.String(),
		"owner_id": created.OwnerID.String(),
	})

	scopes, err := queries.ListAgentScopes(ctx.Context(), created.ID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(
		utils.SendResponse(contracts.AgentDetailFromModel(created, scopes), i18n.ToLocalString(ctx, "Agent created successfully")),
	)
}

func listAgents(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	var agents []repository.Agent
	// the manage level (update) sees the whole workspace; everyone else sees
	// only their own agents
	if permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		agents, err = queries.ListAgentsByWorkspace(ctx.Context(), workspaceId)
	} else {
		agents, err = queries.ListAgentsByOwner(ctx.Context(), repository.ListAgentsByOwnerParams{
			WorkspaceID: workspaceId,
			OwnerID:     userId,
		})
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.AgentsFromModels(agents), i18n.ToLocalString(ctx, "Agents fetched successfully")),
	)
}

func getAgent(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}

	scopes, err := queries.ListAgentScopes(ctx.Context(), agent.ID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.AgentDetailFromModel(agent, scopes), i18n.ToLocalString(ctx, "Agent fetched successfully")),
	)
}

type updateAgentStatusRequest struct {
	Status string `json:"status"`
}

func updateAgentStatus(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}

	var req updateAgentStatusRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	if !validStatusTransition(agent.Status, req.Status) {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid status change"))
	}

	updated, err := queries.UpdateAgentStatus(ctx.Context(), repository.UpdateAgentStatusParams{
		ID:          agent.ID,
		WorkspaceID: agent.WorkspaceID,
		Status:      req.Status,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// a paused or archived agent must not leave work waiting on a decision
	if req.Status != "active" {
		if err := queries.CancelPendingApprovalsForAgent(ctx.Context(), agent.ID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		_ = queries.CancelWaitingRunsForAgent(ctx.Context(), agent.ID)
	}

	go utils.LogInfo(agentStatusEventCode(req.Status), utils.GetUserEmailFromCtx(ctx), agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(),
		"owner_id": agent.OwnerID.String(),
	})
	if req.Status != "active" {
		notifications.NotifyAgentUser(ctx.Context(), queries, agent.WorkspaceID, agent.OwnerID, "Agent "+req.Status,
			agent.Name+" is now "+req.Status+".", fmt.Sprintf("/app/%s/agents", agent.WorkspaceID), agent.ID)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.AgentFromModel(updated), i18n.ToLocalString(ctx, "Agent updated successfully")),
	)
}

type updateAgentScopesRequest struct {
	Scopes []agentScopeInput `json:"scopes"`
}

func updateAgentScopes(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}

	var req updateAgentScopesRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}

	requested, err := requestedPermissions(req.Scopes, agent.OwnerID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, err.Error()))
	}

	// validate against the owner's permissions, not the caller's: an admin
	// managing someone else's agent cannot widen it past its owner
	ownerPermissions, err := permissionservice.GetUserPermissions(ctx.Context(), agent.OwnerID, agent.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !permissionservice.CanGrantPermissions(ownerPermissions, requested) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot grant permissions you do not hold"))
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.DeleteAgentScopes(ctx.Context(), agent.ID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	for _, scope := range requested {
		if err := txQueries.AddAgentScope(ctx.Context(), repository.AddAgentScopeParams{
			AgentID:    agent.ID,
			ObjectType: string(scope.ObjectType),
			Level:      int32(scope.Level),
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventScopesUpdated, utils.GetUserEmailFromCtx(ctx), agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(),
		"owner_id": agent.OwnerID.String(),
	})

	scopes, err := queries.ListAgentScopes(ctx.Context(), agent.ID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.AgentDetailFromModel(agent, scopes), i18n.ToLocalString(ctx, "Agent scopes updated successfully")),
	)
}

// loadManageableAgent returns an agent the caller owns, or one they can manage
// with the agent manage level (update). It also enforces workspace membership
// of the agent itself.
func loadManageableAgent(ctx *fiber.Ctx, queries *repository.Queries) (repository.Agent, error) {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return repository.Agent{}, fiber.NewError(fiber.StatusUnauthorized)
	}

	agentId, err := utils.StringToUuid(ctx.Params("agentId"))
	if err != nil {
		return repository.Agent{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid agent ID"))
	}

	agent, err := queries.GetAgentById(ctx.Context(), agentId)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Agent{}, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Agent not found"))
	}
	if err != nil {
		return repository.Agent{}, fiber.NewError(fiber.StatusInternalServerError)
	}
	if agent.WorkspaceID != workspaceId {
		return repository.Agent{}, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Agent not found"))
	}
	if agent.OwnerID != userId && !permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return repository.Agent{}, fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot manage this agent"))
	}

	return agent, nil
}
