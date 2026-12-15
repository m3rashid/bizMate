package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	agentdomain "bizMate/agents"
	"bizMate/apis/permissions"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func listApprovals(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// managers see the whole workspace's pending approvals; everyone else
	// sees their own
	ownerID := pgtype.UUID{Bytes: userId, Valid: true}
	if permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		ownerID = pgtype.UUID{}
	}

	cards, err := queries.ListPendingApprovalCards(r.Context(), repository.ListPendingApprovalCardsParams{
		WorkspaceID: workspaceId,
		OwnerID:     ownerID,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.ApprovalCardsFromRows(cards), i18n.ToLocalStringCtx(r.Context(), "Approvals fetched successfully")),
	)
	return nil
}

func getApproval(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	approvalId, err := utils.StringToUuid(r.PathValue("approvalId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	approval, err := queries.GetApprovalRequest(r.Context(), approvalId)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	action, err := queries.GetAgentAction(r.Context(), approval.ActionID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	run, err := queries.GetAgentRun(r.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if approval.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot view this approval"))
	}

	agent, err := queries.GetAgentById(r.Context(), run.AgentID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	detail := contracts.ApprovalDetail{
		Approval: contracts.ApprovalRequestFromModel(approval),
		Action: contracts.ApprovalAction{
			ID:         action.ID,
			ToolName:   action.ToolName,
			Risk:       action.Risk,
			ObjectType: action.ObjectType,
			ObjectID:   action.ObjectID,
			Status:     action.Status,
			Input:      rawJson(action.Input),
			Diff:       rawJson(action.Diff),
		},
		Run:   contracts.ApprovalRun{ID: run.ID, Prompt: run.Prompt, Status: run.Status},
		Agent: contracts.ApprovalAgent{ID: agent.ID, Name: agent.Name},
	}
	if action.UndoExpiresAt.Valid {
		expires := action.UndoExpiresAt.Time
		detail.Action.UndoExpiresAt = &expires
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Approval fetched successfully")),
	)
	return nil
}

// rawJson keeps jsonb columns as JSON instead of base64-encoded bytes.
func rawJson(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return json.RawMessage(raw)
}

func decideApproval(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	approvalId, err := utils.StringToUuid(r.PathValue("approvalId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval ID"))
	}

	var req contracts.DecideApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Decision must be approve or reject"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	approval, err := queries.GetApprovalRequest(r.Context(), approvalId)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if approval.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot decide this approval"))
	}

	action, err := queries.GetAgentAction(r.Context(), approval.ActionID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	run, err := queries.GetAgentRun(r.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	note := req.Note
	approver := pgtype.UUID{Bytes: userId, Valid: true}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	lockedApproval, err := txQueries.GetApprovalRequestForUpdate(r.Context(), approvalId)
	if err != nil || lockedApproval.Status != "pending" {
		return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This approval was already decided"))
	}
	lockedAction, err := txQueries.GetAgentActionForUpdate(r.Context(), approval.ActionID)
	if err != nil || lockedAction.Status != "pending_approval" {
		return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This action is no longer waiting for approval"))
	}

	if req.Decision == "reject" {
		rejectedCode := "approval_rejected"
		if _, err := txQueries.DecideApprovalRequest(r.Context(), repository.DecideApprovalRequestParams{
			ID: approvalId, Status: "rejected", ApproverID: approver, DecisionNote: &note,
		}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if _, err := txQueries.SetAgentActionStatus(r.Context(), repository.SetAgentActionStatusParams{
			ID: action.ID, Status: "rejected", Status_2: "pending_approval",
		}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if _, err := txQueries.UpdateAgentRunStatus(r.Context(), repository.UpdateAgentRunStatusParams{
			ID: run.ID, Status: "canceled", ErrorCode: &rejectedCode, Status_2: "waiting_approval",
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This run is no longer waiting for approval"))
			}
			return utils.NewError(http.StatusInternalServerError)
		}
		if err := tx.Commit(r.Context()); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}

		_, _ = (agentdomain.RunStore{Queries: queries}).AppendEvent(r.Context(), run.ID, "approval.decided", map[string]interface{}{"approvalId": approvalId.String(), "decision": "rejected"})
		go utils.LogInfo(repository.AgentEventActionRejected, utils.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "approval_id": approvalId.String(),
		})
		notifications.NotifyAgentUser(r.Context(), queries, workspaceId, approval.OwnerID, "Approval rejected",
			action.ToolName+" was not approved.", fmt.Sprintf("/app/%s/approvals", workspaceId), approvalId)
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Approval rejected")))
		return nil
	}

	// an approver may correct the proposal before it runs; the diff stays in sync
	if req.Decision == "approve" && len(req.Input) > 0 {
		if !json.Valid(req.Input) {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid action input"))
		}
		diff := action.Diff
		var parsed map[string]json.RawMessage
		if json.Unmarshal(diff, &parsed) == nil {
			parsed["after"] = req.Input
			if merged, marshalErr := json.Marshal(parsed); marshalErr == nil {
				diff = merged
			}
		}
		if _, err := txQueries.UpdateAgentActionProposal(r.Context(), repository.UpdateAgentActionProposalParams{
			ID:    action.ID,
			Input: req.Input,
			Diff:  diff,
		}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		action.Input = req.Input
	}

	// the proposal is re-checked at decision time: permissions may have been
	// revoked while the approval was waiting
	registry := agentdomain.DefaultRegistry()
	env := agentdomain.ActorEnv(queries, run)
	_, reason, checkErr := registry.Check(r.Context(), env, action.ToolName)
	deniedCode := ""
	deniedMessage := ""
	if checkErr != nil || reason != permissionservice.ReasonAllowed {
		deniedCode = "permission_denied"
		deniedMessage = "The agent no longer has permission for this action"
	} else {
		exhausted, budgetErr := agentdomain.BudgetExhausted(r.Context(), txQueries, run)
		if budgetErr != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if exhausted {
			deniedCode = "budget_exhausted"
			deniedMessage = "The agent has no budget left for this action"
		}
	}
	if deniedCode != "" {
		_, _ = txQueries.DecideApprovalRequest(r.Context(), repository.DecideApprovalRequestParams{
			ID: approvalId, Status: "canceled", ApproverID: approver, DecisionNote: &note,
		})
		_, _ = txQueries.SetAgentActionStatus(r.Context(), repository.SetAgentActionStatusParams{
			ID: action.ID, Status: "failed", Status_2: "pending_approval",
		})
		_, _ = txQueries.UpdateAgentRunStatus(r.Context(), repository.UpdateAgentRunStatusParams{
			ID: run.ID, Status: "failed", ErrorCode: &deniedCode, Status_2: "waiting_approval",
		})
		if err := tx.Commit(r.Context()); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), deniedMessage))
	}

	if _, err := txQueries.DecideApprovalRequest(r.Context(), repository.DecideApprovalRequestParams{
		ID: approvalId, Status: "approved", ApproverID: approver, DecisionNote: &note,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if _, err := txQueries.SetAgentActionStatus(r.Context(), repository.SetAgentActionStatusParams{
		ID: action.ID, Status: "approved", Status_2: "pending_approval",
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if _, err := txQueries.UpdateAgentRunStatus(r.Context(), repository.UpdateAgentRunStatusParams{
		ID: run.ID, Status: "queued", Status_2: "waiting_approval",
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// canceled or paused after the decision was read: nothing to resume
			return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This run is no longer waiting for approval"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	_, _ = (agentdomain.RunStore{Queries: queries}).AppendEvent(r.Context(), run.ID, "approval.decided", map[string]interface{}{"approvalId": approvalId.String(), "decision": "approved"})
	agentdomain.StartApprovalResume(r.Context(), queries, action.ID)

	go utils.LogInfo(repository.AgentEventActionApproved, utils.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "approval_id": approvalId.String(),
	})
	notifications.NotifyAgentUser(r.Context(), queries, workspaceId, approval.OwnerID, "Approval accepted",
		action.ToolName+" was approved.", fmt.Sprintf("/app/%s/approvals", workspaceId), approvalId)

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Approval accepted")))
	return nil
}

func undoAction(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	actionId, err := utils.StringToUuid(r.PathValue("actionId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid action ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	action, err := queries.GetAgentAction(r.Context(), actionId)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Action not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	run, err := queries.GetAgentRun(r.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Action not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if run.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot undo this action"))
	}

	agentdomain.StartUndo(r.Context(), queries, workspaceId, action.ID)
	utils.SendJSON(w, http.StatusAccepted, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Undo requested")))
	return nil
}

// undoRun reverses every completed, still-undoable action of one run.
func undoRun(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(r, queries)
	if err != nil {
		return err
	}

	actions, err := queries.ListUndoableActionsForRun(r.Context(), run.ID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	for _, action := range actions {
		agentdomain.StartUndo(r.Context(), queries, workspaceId, action.ID)
	}

	utils.SendJSON(w, http.StatusAccepted, utils.SendResponse(contracts.AgentUndoRequested{Requested: len(actions)}, i18n.ToLocalStringCtx(r.Context(), "Undo requested")))
	return nil
}
