package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"bizMate/apis/permissions"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func createAgent(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	var req contracts.CreateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Agent name must be between 1 and 80 characters"))
	}

	approvalPolicy, err := normalizeApprovalPolicy(req.ApprovalPolicy)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval policy"))
	}

	requested, err := requestedPermissions(req.Scopes, userId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), err.Error()))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	policy, err := queries.GetWorkspaceAgentPolicy(r.Context(), workspaceId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Agents are not enabled in this workspace"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	ownerPermissions, err := permissionservice.GetUserPermissions(r.Context(), userId, workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !permissionservice.CanGrantPermissions(ownerPermissions, requested) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot grant permissions you do not hold"))
	}

	agentId, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	created, err := txQueries.CreateAgent(r.Context(), repository.CreateAgentParams{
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
			return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "You already have an agent in this workspace"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	for _, scope := range requested {
		if err := txQueries.AddAgentScope(r.Context(), repository.AddAgentScopeParams{
			AgentID:    created.ID,
			ObjectType: string(scope.ObjectType),
			Level:      int32(scope.Level),
		}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventCreated, utils.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": created.ID.String(),
		"owner_id": created.OwnerID.String(),
	})

	scopes, err := queries.ListAgentScopes(r.Context(), created.ID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusCreated,
		utils.SendResponse(contracts.AgentDetailFromModel(created, scopes), i18n.ToLocalStringCtx(r.Context(), "Agent created successfully")),
	)
	return nil
}

func listAgents(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// the manage level (update) sees the whole workspace; everyone else sees only their own agents
	manageAll := permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate)
	list := func() ([]repository.Agent, error) {
		if manageAll {
			return queries.ListAgentsByWorkspace(r.Context(), workspaceId)
		}
		return queries.ListAgentsByOwner(r.Context(), repository.ListAgentsByOwnerParams{
			WorkspaceID: workspaceId,
			OwnerID:     userId,
		})
	}

	agents, err := list()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// zero-setup: creating the agent on first use keeps the panel from dead-ending at "No agent yet"
	if !hasBuiltinAgent(agents, userId) {
		created, err := ensureDefaultAgent(r.Context(), pgConn, userId, workspaceId)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if created != nil {
			agents = append(agents, *created)
		}
	}
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.AgentsFromModels(agents), i18n.ToLocalStringCtx(r.Context(), "Agents fetched successfully")),
	)
	return nil
}

func getAgent(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	scopes, err := queries.ListAgentScopes(r.Context(), agent.ID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.AgentDetailFromModel(agent, scopes), i18n.ToLocalStringCtx(r.Context(), "Agent fetched successfully")),
	)
	return nil
}

func updateAgentStatus(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	var req contracts.UpdateAgentStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	if !validStatusTransition(agent.Status, req.Status) {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid status change"))
	}

	updated, err := queries.UpdateAgentStatus(r.Context(), repository.UpdateAgentStatusParams{
		ID:          agent.ID,
		WorkspaceID: agent.WorkspaceID,
		Status:      req.Status,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// a paused or archived agent must not leave work waiting on a decision
	if req.Status != "active" {
		if err := queries.CancelPendingApprovalsForAgent(r.Context(), agent.ID); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		_ = queries.CancelWaitingRunsForAgent(r.Context(), agent.ID)
	}

	go utils.LogInfo(agentStatusEventCode(req.Status), utils.UserEmailFromContext(r.Context()), agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(),
		"owner_id": agent.OwnerID.String(),
	})
	if req.Status != "active" {
		notifications.NotifyAgentUser(r.Context(), queries, agent.WorkspaceID, agent.OwnerID, "Agent "+req.Status,
			agent.Name+" is now "+req.Status+".", fmt.Sprintf("/app/%s/agents", agent.WorkspaceID), agent.ID)
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.AgentFromModel(updated), i18n.ToLocalStringCtx(r.Context(), "Agent updated successfully")),
	)
	return nil
}

func updateAgentScopes(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	var req contracts.UpdateAgentScopesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}

	requested, err := requestedPermissions(req.Scopes, agent.OwnerID)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), err.Error()))
	}

	// validate against the owner's permissions, not the caller's: an admin cannot widen someone else's agent.
	ownerPermissions, err := permissionservice.GetUserPermissions(r.Context(), agent.OwnerID, agent.WorkspaceID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !permissionservice.CanGrantPermissions(ownerPermissions, requested) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot grant permissions you do not hold"))
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.DeleteAgentScopes(r.Context(), agent.ID); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	for _, scope := range requested {
		if err := txQueries.AddAgentScope(r.Context(), repository.AddAgentScopeParams{
			AgentID:    agent.ID,
			ObjectType: string(scope.ObjectType),
			Level:      int32(scope.Level),
		}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventScopesUpdated, utils.UserEmailFromContext(r.Context()), agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(),
		"owner_id": agent.OwnerID.String(),
	})

	scopes, err := queries.ListAgentScopes(r.Context(), agent.ID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.AgentDetailFromModel(agent, scopes), i18n.ToLocalStringCtx(r.Context(), "Agent scopes updated successfully")),
	)
	return nil
}

// loadManageableAgent returns an agent the caller owns or can manage (update level), enforcing workspace membership.
func loadManageableAgent(r *http.Request, queries *repository.Queries) (repository.Agent, error) {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return repository.Agent{}, utils.NewError(http.StatusUnauthorized)
	}

	agentId, err := utils.StringToUuid(r.PathValue("agentId"))
	if err != nil {
		return repository.Agent{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid agent ID"))
	}

	agent, err := queries.GetAgentById(r.Context(), agentId)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Agent{}, utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Agent not found"))
	}
	if err != nil {
		return repository.Agent{}, utils.NewError(http.StatusInternalServerError)
	}
	if agent.WorkspaceID != workspaceId {
		return repository.Agent{}, utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Agent not found"))
	}
	if agent.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return repository.Agent{}, utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot manage this agent"))
	}

	return agent, nil
}
