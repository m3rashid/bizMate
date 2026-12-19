package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"bizMate/internal/api/authz"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/notifications"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func createAgent(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	var req contracts.CreateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Agent name must be between 1 and 80 characters"))
	}

	approvalPolicy, err := normalizeApprovalPolicy(req.ApprovalPolicy)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval policy"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	policy, err := queries.GetWorkspaceAgentPolicy(r.Context(), workspaceId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Agents are not enabled in this workspace"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	agentId, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	tx, txQueries, err := httpx.BeginTx(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())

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
		if dbx.IsUniqueViolation(err) {
			return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "You already have an agent in this workspace"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(repository.AgentEventCreated, authn.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": created.ID.String(),
		"owner_id": created.OwnerID.String(),
	})

	httpx.SendJSON(w, http.StatusCreated,
		httpx.SendResponse(contracts.AgentDetailFromModel(created), i18n.ToLocalStringCtx(r.Context(), "Agent created successfully")),
	)
	return nil
}

func listAgents(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	queries := httpx.QueriesFromContext(r.Context())

	// the manage level (update) sees the whole workspace; everyone else sees only their own agents
	manageAll := authz.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate)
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
		return httpx.NewError(http.StatusInternalServerError)
	}

	// zero-setup: creating the agent on first use keeps the panel from dead-ending at "No agent yet"
	if !hasBuiltinAgent(agents, userId) {
		pool, err := httpx.PoolFromContextErr(r.Context())
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		created, err := ensureDefaultAgent(r.Context(), pool, userId, workspaceId)
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		if created != nil {
			agents = append(agents, *created)
		}
	}
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentsFromModels(agents), i18n.ToLocalStringCtx(r.Context(), "Agents fetched successfully")),
	)
	return nil
}

func getAgent(w http.ResponseWriter, r *http.Request) error {
	queries := httpx.QueriesFromContext(r.Context())

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentDetailFromModel(agent), i18n.ToLocalStringCtx(r.Context(), "Agent fetched successfully")),
	)
	return nil
}

func updateAgentStatus(w http.ResponseWriter, r *http.Request) error {
	queries := httpx.QueriesFromContext(r.Context())

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	var req contracts.UpdateAgentStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	if !validStatusTransition(agent.Status, req.Status) {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid status change"))
	}

	updated, err := queries.UpdateAgentStatus(r.Context(), repository.UpdateAgentStatusParams{
		ID:          agent.ID,
		WorkspaceID: agent.WorkspaceID,
		Status:      req.Status,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// a paused or archived agent must not leave work waiting on a decision
	if req.Status != "active" {
		if err := queries.CancelPendingApprovalsForAgent(r.Context(), agent.ID); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		_ = queries.CancelWaitingRunsForAgent(r.Context(), agent.ID)
	}

	go jobs.LogInfo(agentStatusEventCode(req.Status), authn.UserEmailFromContext(r.Context()), agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(),
		"owner_id": agent.OwnerID.String(),
	})
	if req.Status != "active" {
		notifications.NotifyAgentUser(r.Context(), queries, agent.WorkspaceID, agent.OwnerID, "Agent "+req.Status,
			agent.Name+" is now "+req.Status+".", fmt.Sprintf("/app/%s/agents", agent.WorkspaceID), agent.ID)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentFromModel(updated), i18n.ToLocalStringCtx(r.Context(), "Agent updated successfully")),
	)
	return nil
}

func updateAgentApprovalPolicy(w http.ResponseWriter, r *http.Request) error {
	queries := httpx.QueriesFromContext(r.Context())

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	var req contracts.UpdateAgentApprovalPolicyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	approvalPolicy := strings.TrimSpace(req.ApprovalPolicy)
	if !validApprovalPolicies[approvalPolicy] {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval policy"))
	}

	updated, err := queries.UpdateAgentApprovalPolicy(r.Context(), repository.UpdateAgentApprovalPolicyParams{
		ID:             agent.ID,
		WorkspaceID:    agent.WorkspaceID,
		ApprovalPolicy: approvalPolicy,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(repository.AgentEventPolicyUpdated, authn.UserEmailFromContext(r.Context()), agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(),
		"owner_id": agent.OwnerID.String(),
	})

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentDetailFromModel(updated), i18n.ToLocalStringCtx(r.Context(), "Agent updated successfully")),
	)
	return nil
}

// loadManageableAgent returns an agent the caller owns or can manage (update level), enforcing workspace membership.
func loadManageableAgent(r *http.Request, queries *repository.Queries) (repository.Agent, error) {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return repository.Agent{}, httpx.NewError(http.StatusUnauthorized)
	}

	agentId, err := shared.StringToUuid(r.PathValue("agentId"))
	if err != nil {
		return repository.Agent{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid agent ID"))
	}

	agent, err := queries.GetAgentById(r.Context(), agentId)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Agent{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Agent not found"))
	}
	if err != nil {
		return repository.Agent{}, httpx.NewError(http.StatusInternalServerError)
	}
	if agent.WorkspaceID != workspaceId {
		return repository.Agent{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Agent not found"))
	}
	if agent.OwnerID != userId && !authz.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return repository.Agent{}, httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot manage this agent"))
	}

	return agent, nil
}
