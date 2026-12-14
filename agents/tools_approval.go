package agents

import (
	"context"
	"encoding/json"

	"bizMate/repository"

	"github.com/google/uuid"
)

// ApprovalStatusTool lets an agent (typically an external one) poll the
// decision on an action it proposed. It only reveals approvals that belong to
// the caller's own agent.
func ApprovalStatusTool() Tool {
	return Tool{
		Name:        "approvals.status",
		Description: "Check whether a proposed action is still pending, approved, rejected or executed.",
		InputSchema: json.RawMessage(`{"type":"object","required":["approval_id"],"properties":{"approval_id":{"type":"string"}}}`),
		ObjectType:  repository.AgentObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in struct {
				ApprovalID string `json:"approval_id"`
			}
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			approvalID, err := uuid.Parse(in.ApprovalID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}

			approval, err := env.Queries.GetApprovalRequest(ctx, approvalID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			action, err := env.Queries.GetAgentAction(ctx, approval.ActionID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			run, err := env.Queries.GetAgentRun(ctx, action.RunID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			if env.Actor.AgentID == nil || run.AgentID != *env.Actor.AgentID {
				return ToolResult{}, ErrInvalidInput
			}

			return ToolResult{
				Content: "Approval is " + approval.Status + ".",
				Data: map[string]interface{}{
					"status":        approval.Status,
					"action_status": action.Status,
					"run_status":    run.Status,
				},
			}, nil
		},
	}
}
