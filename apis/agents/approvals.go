package agents

import (
	"encoding/json"
	"errors"
	"time"

	agentdomain "bizMate/agents"
	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func listApprovals(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	approvals, err := queries.ListPendingApprovalsForWorkspace(ctx.Context(), repository.ListPendingApprovalsForWorkspaceParams{
		OwnerID:     userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if approvals == nil {
		approvals = []repository.ApprovalRequest{}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(approvals, i18n.ToLocalString(ctx, "Approvals fetched successfully")),
	)
}

type decideApprovalRequest struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

func decideApproval(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	approvalId, err := utils.StringToUuid(ctx.Params("approvalId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid approval ID"))
	}

	var req decideApprovalRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Decision must be approve or reject"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	approval, err := queries.GetApprovalRequest(ctx.Context(), approvalId)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Approval not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if approval.OwnerID != userId && !permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot decide this approval"))
	}

	action, err := queries.GetAgentAction(ctx.Context(), approval.ActionID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	run, err := queries.GetAgentRun(ctx.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Approval not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	note := req.Note
	approver := pgtype.UUID{Bytes: userId, Valid: true}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	lockedApproval, err := txQueries.GetApprovalRequestForUpdate(ctx.Context(), approvalId)
	if err != nil || lockedApproval.Status != "pending" {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This approval was already decided"))
	}
	lockedAction, err := txQueries.GetAgentActionForUpdate(ctx.Context(), approval.ActionID)
	if err != nil || lockedAction.Status != "pending_approval" {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action is no longer waiting for approval"))
	}

	if req.Decision == "reject" {
		rejectedCode := "approval_rejected"
		if _, err := txQueries.DecideApprovalRequest(ctx.Context(), repository.DecideApprovalRequestParams{
			ID: approvalId, Status: "rejected", ApproverID: approver, DecisionNote: &note,
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if _, err := txQueries.SetAgentActionStatus(ctx.Context(), repository.SetAgentActionStatusParams{
			ID: action.ID, Status: "rejected", Status_2: "pending_approval",
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if _, err := txQueries.UpdateAgentRunStatus(ctx.Context(), repository.UpdateAgentRunStatusParams{
			ID: run.ID, Status: "canceled", ErrorCode: &rejectedCode, Status_2: "waiting_approval",
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if err := tx.Commit(ctx.Context()); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		go utils.LogInfo(repository.AgentEventActionRejected, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "approval_id": approvalId.String(),
		})
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Approval rejected")))
	}

	// the proposal is re-checked at decision time: permissions may have been
	// revoked while the approval was waiting
	registry := agentdomain.DefaultRegistry()
	env := agentdomain.ActorEnv(queries, run)
	if _, reason, checkErr := registry.Check(ctx.Context(), env, action.ToolName); checkErr != nil || reason != permissionservice.ReasonAllowed {
		deniedCode := "permission_denied"
		_, _ = txQueries.DecideApprovalRequest(ctx.Context(), repository.DecideApprovalRequestParams{
			ID: approvalId, Status: "canceled", ApproverID: approver, DecisionNote: &note,
		})
		_, _ = txQueries.SetAgentActionStatus(ctx.Context(), repository.SetAgentActionStatusParams{
			ID: action.ID, Status: "failed", Status_2: "pending_approval",
		})
		_, _ = txQueries.UpdateAgentRunStatus(ctx.Context(), repository.UpdateAgentRunStatusParams{
			ID: run.ID, Status: "failed", ErrorCode: &deniedCode, Status_2: "waiting_approval",
		})
		if err := tx.Commit(ctx.Context()); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "The agent no longer has permission for this action"))
	}

	if _, err := txQueries.DecideApprovalRequest(ctx.Context(), repository.DecideApprovalRequestParams{
		ID: approvalId, Status: "approved", ApproverID: approver, DecisionNote: &note,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := txQueries.SetAgentActionStatus(ctx.Context(), repository.SetAgentActionStatusParams{
		ID: action.ID, Status: "approved", Status_2: "pending_approval",
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := txQueries.UpdateAgentRunStatus(ctx.Context(), repository.UpdateAgentRunStatusParams{
		ID: run.ID, Status: "queued", Status_2: "waiting_approval",
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	agentdomain.StartApprovalResume(ctx.Context(), queries, action.ID)

	go utils.LogInfo(repository.AgentEventActionApproved, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "approval_id": approvalId.String(),
	})

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Approval accepted")))
}

func undoAction(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	actionId, err := utils.StringToUuid(ctx.Params("actionId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid action ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	action, err := queries.GetAgentAction(ctx.Context(), actionId)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Action not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	run, err := queries.GetAgentRun(ctx.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Action not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if run.OwnerID != userId && !permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot undo this action"))
	}

	if action.Status != "done" {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "Only completed actions can be undone"))
	}
	if action.UndoPayload == nil || !action.UndoExpiresAt.Valid || action.UndoExpiresAt.Time.Before(time.Now()) {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "The undo window has closed"))
	}

	var payload struct {
		Op         string    `json:"op"`
		ObjectType string    `json:"object_type"`
		ObjectID   uuid.UUID `json:"object_id"`
	}
	if err := json.Unmarshal(action.UndoPayload, &payload); err != nil {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action cannot be undone"))
	}

	switch payload.Op {
	case "delete":
		if payload.ObjectType != string(repository.TaskObjectType) {
			return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action cannot be undone"))
		}
		if err := queries.DeleteTask(ctx.Context(), repository.DeleteTaskParams{ID: payload.ObjectID, WorkspaceID: workspaceId}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	case "restore":
		// shortcut: restoring an updated object needs a stored snapshot and a
		// version check; only created objects are undoable for now
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "Restoring an updated object is not supported yet"))
	default:
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action cannot be undone"))
	}

	updated, err := queries.SetAgentActionStatus(ctx.Context(), repository.SetAgentActionStatusParams{
		ID:         action.ID,
		Status:     "undone",
		ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Status_2:   "done",
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	store := agentdomain.RunStore{Queries: queries}
	_, _ = store.AppendEvent(ctx.Context(), run.ID, "action.undone", map[string]interface{}{"actionId": action.ID.String()})

	go utils.LogInfo(repository.AgentEventActionUndone, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(),
	})

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(updated, i18n.ToLocalString(ctx, "Action undone")))
}
