package agents

import (
	"context"
	"errors"
	"strings"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var validApprovalPolicies = map[string]bool{
	"read_only":        true,
	"ask":              true,
	"act_within_scope": true,
}

var validAgentStatuses = map[string]bool{
	"active":   true,
	"paused":   true,
	"archived": true,
}

// knownObjectTypes mirrors repository.ObjectType constants; typos would silently disable caps/approval guardrails.
var knownObjectTypes = map[string]bool{
	string(repository.UserObjectType):            true,
	string(repository.WorkspaceObjectType):       true,
	string(repository.WorkspaceInviteObjectType): true,
	string(repository.FormObjectType):            true,
	string(repository.FormResponsesObjectType):   true,
	string(repository.FormAnalysisObjectType):    true,
	string(repository.PermissionObjectType):      true,
	string(repository.RoleObjectType):            true,
	string(repository.ActivityObjectType):        true,
	string(repository.CalendarEventObjectType):   true,
	string(repository.TaskObjectType):            true,
	string(repository.ProjectObjectType):         true,
	string(repository.WorkflowObjectType):        true,
	string(repository.AgentObjectType):           true,
}

const defaultAgentName = "Assistant"

func hasBuiltinAgent(agents []repository.Agent, userId uuid.UUID) bool {
	for _, agent := range agents {
		if agent.OwnerID == userId && agent.Kind == "builtin" {
			return true
		}
	}
	return false
}

// ensureDefaultAgent gives a member their builtin agent on first use instead of an empty panel; the workspace policy still gates it.
func ensureDefaultAgent(ctx context.Context, pgConn *pgxpool.Pool, userId, workspaceId uuid.UUID) (*repository.Agent, error) {
	queries := repository.New(pgConn)
	policy, err := queries.GetWorkspaceAgentPolicy(ctx, workspaceId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	agentId, err := shared.GenerateUuidV7()
	if err != nil {
		return nil, err
	}

	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	created, err := txQueries.CreateAgent(ctx, repository.CreateAgentParams{
		ID:             agentId,
		WorkspaceID:    workspaceId,
		OwnerID:        userId,
		Kind:           "builtin",
		Name:           defaultAgentName,
		ApprovalPolicy: "ask",
	})
	if err != nil {
		if dbx.IsUniqueViolation(err) {
			return nil, nil // another request created it first
		}
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &created, nil
}

func normalizeApprovalPolicy(raw string) (string, error) {
	policy := strings.TrimSpace(raw)
	if policy == "" {
		return "read_only", nil
	}
	if !validApprovalPolicies[policy] {
		return "", errInvalidApprovalPolicy
	}
	return policy, nil
}

func agentStatusEventCode(status string) string {
	switch status {
	case "paused":
		return repository.AgentEventPaused
	case "archived":
		return repository.AgentEventArchived
	default:
		return repository.AgentEventResumed
	}
}

func validStatusTransition(from, to string) bool {
	if !validAgentStatuses[to] {
		return false
	}
	switch to {
	case "active":
		return from == "paused"
	case "paused":
		return from == "active"
	case "archived":
		return from == "active" || from == "paused"
	}
	return false
}
