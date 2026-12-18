package agents

import (
	"context"
	"encoding/json"
	"errors"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/services/credits"
	"bizMate/internal/services/notifications"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrApprovalNotFound     = errors.New("approval not found")
	ErrApprovalDecided      = errors.New("approval already decided")
	ErrApprovalStale        = errors.New("approval no longer valid")
	ErrApprovalBudget       = errors.New("budget exhausted")
	ErrApprovalForbidden    = errors.New("approval belongs to another user")
	ErrApprovalRunGone      = errors.New("run is no longer waiting for approval")
	ErrApprovalInvalidInput = errors.New("invalid action input")
)

// BudgetExhausted reports whether the run can afford another step, with the same bucket split as ReserveFor.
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

type ApprovalDecision string

const (
	ApprovalApprove ApprovalDecision = "approve"
	ApprovalReject  ApprovalDecision = "reject"
)

// DecideApprovalInput is one human decision on a pending action.
type DecideApprovalInput struct {
	ApprovalID  uuid.UUID
	ApproverID  uuid.UUID
	WorkspaceID uuid.UUID // zero skips the workspace scope check (callers already scoped)
	CanManage   bool      // caller holds Agent:Update and may decide other users' approvals
	Decision    ApprovalDecision
	Note        string
	// CorrectedInput replaces the proposed input before an approval runs; the stored diff is kept in sync.
	CorrectedInput json.RawMessage
	ActorEmail     string // for the activity log; empty for system callers
}

// ApprovalOutcome reports what the decision resolved, so the transport can respond without re-reading.
type ApprovalOutcome struct {
	ActionID uuid.UUID
	OwnerID  uuid.UUID
	ToolName string
}

// DecideApproval is the only approval state machine: one locked transaction for approve and reject.
// It re-checks actor, permissions and budget at decision time; never widens what the proposal could do.
func DecideApproval(ctx context.Context, queries *repository.Queries, input DecideApprovalInput) (ApprovalOutcome, error) {
	var outcome ApprovalOutcome
	if input.Decision != ApprovalApprove && input.Decision != ApprovalReject {
		return outcome, ErrApprovalInvalidInput
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return outcome, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return outcome, err
	}
	defer tx.Rollback(ctx)
	q := queries.WithTx(tx)

	approval, err := q.GetApprovalRequestForUpdate(ctx, input.ApprovalID)
	if errors.Is(err, pgx.ErrNoRows) {
		return outcome, ErrApprovalNotFound
	}
	if err != nil {
		return outcome, err
	}
	if approval.Status != "pending" {
		return outcome, ErrApprovalDecided
	}
	if approval.OwnerID != input.ApproverID && !input.CanManage {
		return outcome, ErrApprovalForbidden
	}

	action, err := q.GetAgentActionForUpdate(ctx, approval.ActionID)
	if err != nil {
		return outcome, err
	}
	if action.Status != "pending_approval" {
		return outcome, ErrApprovalStale
	}

	run, err := q.GetAgentRun(ctx, action.RunID)
	if errors.Is(err, pgx.ErrNoRows) {
		return outcome, ErrApprovalNotFound
	}
	if err != nil {
		return outcome, err
	}
	if input.WorkspaceID != uuid.Nil && run.WorkspaceID != input.WorkspaceID {
		return outcome, ErrApprovalNotFound
	}
	outcome = ApprovalOutcome{ActionID: action.ID, OwnerID: run.OwnerID, ToolName: action.ToolName}

	approver := pgtype.UUID{Bytes: input.ApproverID, Valid: true}
	note := input.Note

	if input.Decision == ApprovalReject {
		if _, err := q.DecideApprovalRequest(ctx, repository.DecideApprovalRequestParams{
			ID: input.ApprovalID, Status: "rejected", ApproverID: approver, DecisionNote: &note,
		}); err != nil {
			return outcome, err
		}
		if _, err := q.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
			ID: action.ID, Status: "rejected", Status_2: "pending_approval",
		}); err != nil {
			return outcome, err
		}
		code := "approval_rejected"
		if _, err := q.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
			ID: run.ID, Status: "canceled", ErrorCode: &code, Status_2: "waiting_approval",
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return outcome, ErrApprovalRunGone
			}
			return outcome, err
		}
		if err := tx.Commit(ctx); err != nil {
			return outcome, err
		}

		_, _ = (RunStore{Queries: queries}).AppendEvent(ctx, run.ID, "approval.decided", map[string]interface{}{
			"approvalId": input.ApprovalID.String(), "decision": "rejected",
		})
		go jobs.LogInfo(repository.AgentEventActionRejected, input.ActorEmail, run.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(), "approval_id": input.ApprovalID.String(),
		})
		notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, "Approval rejected",
			agentName(ctx, queries, run)+"'s action was rejected.", "/app/"+run.WorkspaceID.String()+"/approvals", input.ApprovalID)
		return outcome, nil
	}

	// a read-only agent may not create or edit, even through a proposal made before its mode changed
	if agentRow, err := q.GetAgentById(ctx, run.AgentID); err == nil && agentRow.ApprovalPolicy == ApprovalPolicyReadOnly {
		if err := cancelStaleDecision(ctx, q, input.ApprovalID, action, run, "agent_read_only"); err != nil {
			return outcome, err
		}
		if err := tx.Commit(ctx); err != nil {
			return outcome, err
		}
		return outcome, ErrApprovalStale
	}

	if len(input.CorrectedInput) > 0 {
		if !json.Valid(input.CorrectedInput) {
			return outcome, ErrApprovalInvalidInput
		}
		diff := action.Diff
		var parsed map[string]json.RawMessage
		if json.Unmarshal(diff, &parsed) == nil {
			parsed["after"] = input.CorrectedInput
			if merged, marshalErr := json.Marshal(parsed); marshalErr == nil {
				diff = merged
			}
		}
		if _, err := q.UpdateAgentActionProposal(ctx, repository.UpdateAgentActionProposalParams{
			ID:    action.ID,
			Input: input.CorrectedInput,
			Diff:  diff,
		}); err != nil {
			return outcome, err
		}
		action.Input = input.CorrectedInput
	}

	// the proposal is re-checked at decision time: permissions may have been revoked while the approval waited
	env := ActorEnv(q, run)
	_, reason, checkErr := DefaultRegistry().Check(ctx, env, action.ToolName)
	if checkErr != nil || reason != permissionservice.ReasonAllowed {
		if err := cancelStaleDecision(ctx, q, input.ApprovalID, action, run, "permission_denied"); err != nil {
			return outcome, err
		}
		if err := tx.Commit(ctx); err != nil {
			return outcome, err
		}
		return outcome, ErrApprovalStale
	}

	exhausted, err := BudgetExhausted(ctx, q, run)
	if err != nil {
		return outcome, err
	}
	if exhausted {
		if err := cancelStaleDecision(ctx, q, input.ApprovalID, action, run, "budget_exhausted"); err != nil {
			return outcome, err
		}
		if err := tx.Commit(ctx); err != nil {
			return outcome, err
		}
		return outcome, ErrApprovalBudget
	}

	if _, err := q.DecideApprovalRequest(ctx, repository.DecideApprovalRequestParams{
		ID: input.ApprovalID, Status: "approved", ApproverID: approver, DecisionNote: &note,
	}); err != nil {
		return outcome, err
	}
	if _, err := q.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID: action.ID, Status: "approved", Status_2: "pending_approval",
	}); err != nil {
		return outcome, err
	}
	if _, err := q.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID: run.ID, Status: "queued", Status_2: "waiting_approval",
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return outcome, ErrApprovalRunGone
		}
		return outcome, err
	}
	if err := tx.Commit(ctx); err != nil {
		return outcome, err
	}

	_, _ = (RunStore{Queries: queries}).AppendEvent(ctx, run.ID, "approval.decided", map[string]interface{}{
		"approvalId": input.ApprovalID.String(), "decision": "approved",
	})
	go jobs.LogInfo(repository.AgentEventActionApproved, input.ActorEmail, run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(), "approval_id": input.ApprovalID.String(),
	})
	notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, "Approval accepted",
		agentName(ctx, queries, run)+"'s action was approved and is running.", "/app/"+run.WorkspaceID.String()+"/approvals", input.ApprovalID)
	StartApprovalResume(ctx, queries, action.ID)
	return outcome, nil
}

func agentName(ctx context.Context, queries *repository.Queries, run repository.AgentRun) string {
	if agentRow, err := queries.GetAgentById(ctx, run.AgentID); err == nil {
		return agentRow.Name
	}
	return "Your agent"
}

// cancelStaleDecision resolves invalid decisions: approval canceled, action and run failed with code, no orphan waits.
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

// ApproveAndResume is the owner-only convenience wrapper kept for MCP callers and existing tests.
func ApproveAndResume(ctx context.Context, queries *repository.Queries, approvalID, approverID uuid.UUID, note string) (uuid.UUID, error) {
	outcome, err := DecideApproval(ctx, queries, DecideApprovalInput{
		ApprovalID: approvalID, ApproverID: approverID, Decision: ApprovalApprove, Note: note,
	})
	return outcome.ActionID, err
}

// RejectApproval is the owner-only convenience wrapper kept for MCP callers.
func RejectApproval(ctx context.Context, queries *repository.Queries, approvalID, approverID uuid.UUID, note string) error {
	_, err := DecideApproval(ctx, queries, DecideApprovalInput{
		ApprovalID: approvalID, ApproverID: approverID, Decision: ApprovalReject, Note: note,
	})
	return err
}
