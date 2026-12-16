package agents

import (
	"context"
	"errors"

	"bizMate/repository"
	"bizMate/services/credits"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrApprovalNotFound = errors.New("approval not found")
	ErrApprovalDecided  = errors.New("approval already decided")
	ErrApprovalStale    = errors.New("approval no longer valid")
	ErrApprovalBudget   = errors.New("budget exhausted")
)

// BudgetExhausted reports whether the run can afford another step. A
// scheduled run draws from the workspace background bucket only, everything
// else from the pool plus the owner's allowance - the same split the meter
// charges (services/credits ReserveFor).
func BudgetExhausted(ctx context.Context, q *repository.Queries, run repository.AgentRun) (bool, error) {
	policy, err := q.GetWorkspaceAgentPolicy(ctx, run.WorkspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}

	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}
	if run.Trigger == "schedule" {
		if !policy.BackgroundEnabled || policy.BackgroundLimit <= 0 {
			return true, nil
		}
		background, err := q.GetBackgroundAccount(ctx, repository.GetBackgroundAccountParams{WorkspaceID: run.WorkspaceID, PeriodStart: period})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		return err == nil && background.Used+background.Reserved >= background.Limit, nil
	}
	if policy.PoolLimit <= 0 {
		return true, nil
	}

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

// ApproveAndResume re-checks the actor and budget, approves the pending action
// and starts its execution. It never widens what the agent may do.
func ApproveAndResume(ctx context.Context, queries *repository.Queries, approvalID, approverID uuid.UUID, note string) (uuid.UUID, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	q := queries.WithTx(tx)

	approval, err := q.GetApprovalRequestForUpdate(ctx, approvalID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrApprovalNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if approval.Status != "pending" {
		return uuid.Nil, ErrApprovalDecided
	}
	if approval.OwnerID != approverID {
		return uuid.Nil, ErrApprovalStale
	}

	action, err := q.GetAgentActionForUpdate(ctx, approval.ActionID)
	if err != nil {
		return uuid.Nil, err
	}
	if action.Status != "pending_approval" {
		return uuid.Nil, ErrApprovalStale
	}

	run, err := q.GetAgentRun(ctx, action.RunID)
	if err != nil {
		return uuid.Nil, err
	}

	tool, ok := DefaultRegistry().Get(action.ToolName)
	if !ok {
		return uuid.Nil, ErrApprovalStale
	}
	agentID := run.AgentID
	reason, err := permissionservice.CanActor(ctx, permissionservice.Actor{
		UserID:      run.OwnerID,
		WorkspaceID: run.WorkspaceID,
		AgentID:     &agentID,
	}, tool.ObjectType, uuid.Nil, tool.Level)
	if err != nil {
		return uuid.Nil, err
	}
	if reason != permissionservice.ReasonAllowed {
		if err := cancelStaleDecision(ctx, q, approvalID, action, run, "permission_denied"); err != nil {
			return uuid.Nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return uuid.Nil, err
		}
		return uuid.Nil, ErrApprovalStale
	}

	exhausted, err := BudgetExhausted(ctx, q, run)
	if err != nil {
		return uuid.Nil, err
	}
	if exhausted {
		if err := cancelStaleDecision(ctx, q, approvalID, action, run, "budget_exhausted"); err != nil {
			return uuid.Nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return uuid.Nil, err
		}
		return uuid.Nil, ErrApprovalBudget
	}

	if _, err := q.DecideApprovalRequest(ctx, repository.DecideApprovalRequestParams{
		ID: approvalID, Status: "approved",
		ApproverID:   pgtype.UUID{Bytes: approverID, Valid: true},
		DecisionNote: &note,
	}); err != nil {
		return uuid.Nil, err
	}
	if _, err := q.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID: action.ID, Status: "approved", Status_2: "pending_approval",
	}); err != nil {
		return uuid.Nil, err
	}
	if _, err := q.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID: run.ID, Status: "queued", Status_2: "waiting_approval",
	}); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}

	_, _ = (RunStore{Queries: queries}).AppendEvent(ctx, run.ID, "approval.decided", map[string]interface{}{
		"approvalId": approvalID.String(), "decision": "approved",
	})
	go utils.LogInfo(repository.AgentEventActionApproved, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(), "approval_id": approvalID.String(),
	})
	agentName := "Your agent"
	if agentRow, err := queries.GetAgentById(ctx, run.AgentID); err == nil {
		agentName = agentRow.Name
	}
	notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, "Approval accepted",
		agentName+"'s action was approved and is running.", "/app/"+run.WorkspaceID.String()+"/approvals", approvalID)
	StartApprovalResume(ctx, queries, action.ID)
	return action.ID, nil
}

// cancelStaleDecision resolves a decision that is no longer valid: the
// approval is canceled, the action failed and the run failed with a code, so
// nothing is left waiting forever.
func cancelStaleDecision(ctx context.Context, q *repository.Queries, approvalID uuid.UUID, action repository.AgentAction, run repository.AgentRun, code string) error {
	if _, err := q.DecideApprovalRequest(ctx, repository.DecideApprovalRequestParams{
		ID: approvalID, Status: "canceled", DecisionNote: &code,
	}); err != nil {
		return err
	}
	if _, err := q.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID: action.ID, Status: "failed", Status_2: "pending_approval",
	}); err != nil {
		return err
	}
	_, _ = q.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID: run.ID, Status: "failed", ErrorCode: &code, Status_2: "waiting_approval",
	})
	return nil
}

// RejectApproval declines a pending action on behalf of its owner.
func RejectApproval(ctx context.Context, queries *repository.Queries, approvalID, approverID uuid.UUID, note string) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := queries.WithTx(tx)

	approval, err := q.GetApprovalRequestForUpdate(ctx, approvalID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrApprovalNotFound
	}
	if err != nil {
		return err
	}
	if approval.Status != "pending" {
		return ErrApprovalDecided
	}
	if approval.OwnerID != approverID {
		return ErrApprovalStale
	}

	action, err := q.GetAgentActionForUpdate(ctx, approval.ActionID)
	if err != nil {
		return err
	}
	if action.Status != "pending_approval" {
		return ErrApprovalStale
	}

	if _, err := q.DecideApprovalRequest(ctx, repository.DecideApprovalRequestParams{
		ID: approvalID, Status: "rejected",
		ApproverID:   pgtype.UUID{Bytes: approverID, Valid: true},
		DecisionNote: &note,
	}); err != nil {
		return err
	}
	if _, err := q.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID: action.ID, Status: "rejected", Status_2: "pending_approval",
	}); err != nil {
		return err
	}
	code := "approval_rejected"
	if _, err := q.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID: action.RunID, Status: "canceled", ErrorCode: &code, Status_2: "waiting_approval",
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	_, _ = (RunStore{Queries: queries}).AppendEvent(ctx, action.RunID, "approval.decided", map[string]interface{}{
		"approvalId": approvalID.String(), "decision": "rejected",
	})
	if run, err := queries.GetAgentRun(ctx, action.RunID); err == nil {
		go utils.LogInfo(repository.AgentEventActionRejected, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(), "approval_id": approvalID.String(),
		})
		agentName := "Your agent"
		if agentRow, err := queries.GetAgentById(ctx, run.AgentID); err == nil {
			agentName = agentRow.Name
		}
		notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, "Approval rejected",
			agentName+"'s action was rejected.", "/app/"+run.WorkspaceID.String()+"/approvals", approvalID)
	}
	return nil
}
