package agents

import (
	"context"
	"encoding/json"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

// The three agent modes, stored in agents.approval_policy.
const (
	ApprovalPolicyReadOnly = "read_only"
	ApprovalPolicyManual   = "ask"
	ApprovalPolicyAuto     = "act_within_scope"
)

// ReasonReadOnlyAgent denies every write for an agent in read-only mode.
const ReasonReadOnlyAgent permissionservice.Reason = "agent_read_only"

func LoadApprovalFloor(ctx context.Context, queries *repository.Queries, workspaceID uuid.UUID) map[string]bool {
	floor := map[string]bool{}
	if policyRow, err := queries.GetWorkspaceAgentPolicy(ctx, workspaceID); err == nil {
		var objectTypes []string
		_ = json.Unmarshal(policyRow.ApprovalFloor, &objectTypes)
		for _, objectType := range objectTypes {
			floor[objectType] = true
		}
	}
	return floor
}

// NeedsHumanApproval is the shared write policy for the internal runtime and MCP.
func NeedsHumanApproval(tool Tool, approvalPolicy string, approvalFloor map[string]bool) bool {
	return needsHumanApproval(tool, approvalPolicy, approvalFloor)
}

// needsHumanApproval: writes need a person; act-within-scope never covers high-risk writes or approval-floor objects.
func needsHumanApproval(tool Tool, approvalPolicy string, approvalFloor map[string]bool) bool {
	if tool.Risk == RiskRead {
		return false
	}
	if tool.Risk == RiskHighWrite || approvalFloor[string(tool.ObjectType)] {
		return true
	}
	return approvalPolicy != ApprovalPolicyAuto
}

// PrepareWrite is the one write gate for the internal runtime and MCP: it decides whether a write
// must be proposed, and pre-generates the object id for creates that execute directly.
func PrepareWrite(env ToolEnv, tool Tool, approvalPolicy string, approvalFloor map[string]bool) (ToolEnv, bool, error) {
	// read-only never proposes: nothing may be created or edited, even with a later approval
	if tool.Risk != RiskRead && approvalPolicy == ApprovalPolicyReadOnly {
		return env, false, &DeniedError{Reason: ReasonReadOnlyAgent}
	}
	if needsHumanApproval(tool, approvalPolicy, approvalFloor) {
		return env, true, nil
	}
	if tool.Undo == UndoDelete {
		objectID, err := shared.GenerateUuidV7()
		if err != nil {
			return env, false, err
		}
		env.ObjectID = objectID
	}
	return env, false, nil
}
