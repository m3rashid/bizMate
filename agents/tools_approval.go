package agents

import (
	"context"
	"encoding/json"

	"bizMate/repository"

	"github.com/google/uuid"
)

type approvalStatusInput struct {
	ApprovalID string `json:"approval_id"`
}

type approvalStatus struct {
	Status       string `json:"status"`
	ActionStatus string `json:"action_status"`
	RunStatus    string `json:"run_status"`
}

// ApprovalStatusTool lets an agent (typically an external one) poll the
// decision on an action it proposed. It only reveals approvals that belong to
// the caller's own agent.
func ApprovalStatusTool() Tool {
	return NewQueriesTool("approvals.status", func(ctx context.Context, env ToolEnv, in approvalStatusInput) (approvalStatus, error) {
		approvalID, err := uuid.Parse(in.ApprovalID)
		if err != nil {
			return approvalStatus{}, ErrInvalidInput
		}

		approval, err := env.Queries.GetApprovalRequest(ctx, approvalID)
		if err != nil {
			return approvalStatus{}, ErrInvalidInput
		}
		action, err := env.Queries.GetAgentAction(ctx, approval.ActionID)
		if err != nil {
			return approvalStatus{}, ErrInvalidInput
		}
		run, err := env.Queries.GetAgentRun(ctx, action.RunID)
		if err != nil {
			return approvalStatus{}, ErrInvalidInput
		}
		if env.Actor.AgentID == nil || run.AgentID != *env.Actor.AgentID {
			return approvalStatus{}, ErrInvalidInput
		}

		return approvalStatus{Status: approval.Status, ActionStatus: action.Status, RunStatus: run.Status}, nil
	}, ToolOptions[approvalStatusInput, approvalStatus]{
		Description: "Check whether a proposed action is still pending, approved, rejected or executed.",
		Schema:      json.RawMessage(`{"type":"object","required":["approval_id"],"properties":{"approval_id":{"type":"string"}}}`),
		ObjectType:  repository.AgentObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Summary:     func(out approvalStatus) string { return "Approval is " + out.Status + "." },
	})
}
