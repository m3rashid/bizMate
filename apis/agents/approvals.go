package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	agentdomain "bizMate/agents"
	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/credits"
	"bizMate/services/notifications"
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

	// managers see the whole workspace's pending approvals; everyone else
	// sees their own
	ownerID := pgtype.UUID{Bytes: userId, Valid: true}
	if permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		ownerID = pgtype.UUID{}
	}

	cards, err := queries.ListPendingApprovalCards(ctx.Context(), repository.ListPendingApprovalCardsParams{
		WorkspaceID: workspaceId,
		OwnerID:     ownerID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if cards == nil {
		cards = []repository.ListPendingApprovalCardsRow{}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(cards, i18n.ToLocalString(ctx, "Approvals fetched successfully")),
	)
}

type approvalDetailAction struct {
	ID            uuid.UUID       `json:"id"`
	ToolName      string          `json:"tool_name"`
	Risk          string          `json:"risk"`
	ObjectType    string          `json:"object_type"`
	ObjectID      uuid.UUID       `json:"object_id"`
	Status        string          `json:"status"`
	Input         json.RawMessage `json:"input"`
	Diff          json.RawMessage `json:"diff"`
	UndoExpiresAt *time.Time      `json:"undo_expires_at,omitempty"`
}

type approvalDetailRun struct {
	ID     uuid.UUID `json:"id"`
	Prompt string    `json:"prompt"`
	Status string    `json:"status"`
}

type approvalDetailAgent struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type approvalDetail struct {
	Approval repository.ApprovalRequest `json:"approval"`
	Action   approvalDetailAction       `json:"action"`
	Run      approvalDetailRun          `json:"run"`
	Agent    approvalDetailAgent        `json:"agent"`
}

func getApproval(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	approvalId, err := utils.StringToUuid(ctx.Params("approvalId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid approval ID"))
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
	if approval.OwnerID != userId && !permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot view this approval"))
	}

	agent, err := queries.GetAgentById(ctx.Context(), run.AgentID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	detail := approvalDetail{
		Approval: approval,
		Action: approvalDetailAction{
			ID:         action.ID,
			ToolName:   action.ToolName,
			Risk:       action.Risk,
			ObjectType: action.ObjectType,
			ObjectID:   action.ObjectID,
			Status:     action.Status,
			Input:      rawJson(action.Input),
			Diff:       rawJson(action.Diff),
		},
		Run:   approvalDetailRun{ID: run.ID, Prompt: run.Prompt, Status: run.Status},
		Agent: approvalDetailAgent{ID: agent.ID, Name: agent.Name},
	}
	if action.UndoExpiresAt.Valid {
		expires := action.UndoExpiresAt.Time
		detail.Action.UndoExpiresAt = &expires
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(detail, i18n.ToLocalString(ctx, "Approval fetched successfully")),
	)
}

// rawJson keeps jsonb columns as JSON instead of base64-encoded bytes.
func rawJson(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return json.RawMessage(raw)
}

type decideApprovalRequest struct {
	Decision string          `json:"decision"`
	Note     string          `json:"note"`
	Input    json.RawMessage `json:"input"`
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

		_, _ = (agentdomain.RunStore{Queries: queries}).AppendEvent(ctx.Context(), run.ID, "approval.decided", map[string]interface{}{"approvalId": approvalId.String(), "decision": "rejected"})
		go utils.LogInfo(repository.AgentEventActionRejected, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "approval_id": approvalId.String(),
		})
		notifications.NotifyAgentUser(ctx.Context(), queries, workspaceId, approval.OwnerID, "Approval rejected",
			action.ToolName+" was not approved.", fmt.Sprintf("/app/%s/approvals", workspaceId), approvalId)
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Approval rejected")))
	}

	// an approver may correct the proposal before it runs; the diff stays in sync
	if req.Decision == "approve" && len(req.Input) > 0 {
		if !json.Valid(req.Input) {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid action input"))
		}
		diff := action.Diff
		var parsed map[string]json.RawMessage
		if json.Unmarshal(diff, &parsed) == nil {
			parsed["after"] = req.Input
			if merged, marshalErr := json.Marshal(parsed); marshalErr == nil {
				diff = merged
			}
		}
		if _, err := txQueries.UpdateAgentActionProposal(ctx.Context(), repository.UpdateAgentActionProposalParams{
			ID:    action.ID,
			Input: req.Input,
			Diff:  diff,
		}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		action.Input = req.Input
	}

	// the proposal is re-checked at decision time: permissions may have been
	// revoked while the approval was waiting
	registry := agentdomain.DefaultRegistry()
	env := agentdomain.ActorEnv(queries, run)
	_, reason, checkErr := registry.Check(ctx.Context(), env, action.ToolName)
	deniedCode := ""
	deniedMessage := ""
	if checkErr != nil || reason != permissionservice.ReasonAllowed {
		deniedCode = "permission_denied"
		deniedMessage = "The agent no longer has permission for this action"
	} else {
		exhausted, budgetErr := approvalBudgetExhausted(ctx.Context(), txQueries, run)
		if budgetErr != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if exhausted {
			deniedCode = "budget_exhausted"
			deniedMessage = "The agent has no budget left for this action"
		}
	}
	if deniedCode != "" {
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
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, deniedMessage))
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

	_, _ = (agentdomain.RunStore{Queries: queries}).AppendEvent(ctx.Context(), run.ID, "approval.decided", map[string]interface{}{"approvalId": approvalId.String(), "decision": "approved"})
	agentdomain.StartApprovalResume(ctx.Context(), queries, action.ID)

	go utils.LogInfo(repository.AgentEventActionApproved, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "approval_id": approvalId.String(),
	})
	notifications.NotifyAgentUser(ctx.Context(), queries, workspaceId, approval.OwnerID, "Approval accepted",
		action.ToolName+" was approved.", fmt.Sprintf("/app/%s/approvals", workspaceId), approvalId)

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Approval accepted")))
}

// approvalBudgetExhausted reports whether the run's owner can afford another step.
func approvalBudgetExhausted(ctx context.Context, q *repository.Queries, run repository.AgentRun) (bool, error) {
	policy, err := q.GetWorkspaceAgentPolicy(ctx, run.WorkspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if policy.PoolLimit <= 0 {
		return true, nil
	}

	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}
	pool, err := q.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: run.WorkspaceID, PeriodStart: period})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if err == nil && pool.Used+pool.Reserved >= pool.Limit {
		return true, nil
	}

	allowance, err := q.GetAllowanceAccount(ctx, repository.GetAllowanceAccountParams{
		WorkspaceID: run.WorkspaceID,
		UserID:      pgtype.UUID{Bytes: run.OwnerID, Valid: true},
		PeriodStart: period,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	return err == nil && allowance.Used+allowance.Reserved >= allowance.Limit, nil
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

	updated, err := undoOne(ctx, queries, workspaceId, run, action)
	if err != nil {
		return err
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(updated, i18n.ToLocalString(ctx, "Action undone")))
}

// undoRun reverses every completed, still-undoable action of one run.
func undoRun(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(ctx, queries)
	if err != nil {
		return err
	}

	actions, err := queries.ListUndoableActionsForRun(ctx.Context(), run.ID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	undone := 0
	for _, action := range actions {
		if _, err := undoOne(ctx, queries, workspaceId, run, action); err == nil {
			undone++
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(fiber.Map{"undone": undone}, i18n.ToLocalString(ctx, "Actions undone")))
}

func undoOne(ctx *fiber.Ctx, queries *repository.Queries, workspaceId uuid.UUID, run repository.AgentRun, action repository.AgentAction) (repository.AgentAction, error) {
	if action.Status != "done" {
		return repository.AgentAction{}, fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "Only completed actions can be undone"))
	}
	if action.UndoPayload == nil || !action.UndoExpiresAt.Valid || action.UndoExpiresAt.Time.Before(time.Now()) {
		return repository.AgentAction{}, fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "The undo window has closed"))
	}

	var payload struct {
		Op         string    `json:"op"`
		ObjectType string    `json:"object_type"`
		ObjectID   uuid.UUID `json:"object_id"`
	}
	if err := json.Unmarshal(action.UndoPayload, &payload); err != nil {
		return repository.AgentAction{}, fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action cannot be undone"))
	}

	switch payload.Op {
	case "delete":
		if payload.ObjectType != string(repository.TaskObjectType) {
			return repository.AgentAction{}, fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action cannot be undone"))
		}
		if err := queries.DeleteTask(ctx.Context(), repository.DeleteTaskParams{ID: payload.ObjectID, WorkspaceID: workspaceId}); err != nil {
			return repository.AgentAction{}, fiber.NewError(fiber.StatusInternalServerError)
		}
	case "restore":
		// shortcut: restoring an updated object needs a stored snapshot and a
		// version check; only created objects are undoable for now
		return repository.AgentAction{}, fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "Restoring an updated object is not supported yet"))
	default:
		return repository.AgentAction{}, fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This action cannot be undone"))
	}

	updated, err := queries.SetAgentActionStatus(ctx.Context(), repository.SetAgentActionStatusParams{
		ID:         action.ID,
		Status:     "undone",
		ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Status_2:   "done",
	})
	if err != nil {
		return repository.AgentAction{}, fiber.NewError(fiber.StatusInternalServerError)
	}

	_, _ = (agentdomain.RunStore{Queries: queries}).AppendEvent(ctx.Context(), run.ID, "action.undone", map[string]interface{}{"actionId": action.ID.String()})

	go utils.LogInfo(repository.AgentEventActionUndone, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(),
	})

	return updated, nil
}
