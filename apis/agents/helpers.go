package agents

import (
	"context"
	"errors"
	"strings"

	"bizMate/contracts"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

// defaultAgentObjectTypes is what a fresh builtin agent may read: workspace content, never roles, grants or other agents.
var defaultAgentObjectTypes = []repository.ObjectType{
	repository.UserObjectType,
	repository.WorkspaceObjectType,
	repository.FormObjectType,
	repository.FormResponsesObjectType,
	repository.FormAnalysisObjectType,
	repository.ActivityObjectType,
	repository.CalendarEventObjectType,
	repository.TaskObjectType,
	repository.ProjectObjectType,
	repository.WorkflowObjectType,
}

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

	agentId, err := utils.GenerateUuidV7()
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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, nil // another request created it first
		}
		return nil, err
	}
	for _, objectType := range defaultAgentObjectTypes {
		if err := txQueries.AddAgentScope(ctx, repository.AddAgentScopeParams{
			AgentID:    created.ID,
			ObjectType: string(objectType),
			Level:      int32(repository.PermissionLevelRead),
		}); err != nil {
			return nil, err
		}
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

// requestedPermissions converts scopes to permissions so CanGrantPermissions can decide what the owner may delegate.
func requestedPermissions(scopes []contracts.AgentScopeInput, userId uuid.UUID) (repository.RolePermissions, error) {
	out := repository.RolePermissions{}
	seen := map[string]bool{}

	for _, scope := range scopes {
		objectType := strings.TrimSpace(scope.ObjectType)
		if objectType == "" {
			return nil, errObjectTypeRequired
		}
		if seen[objectType] {
			return nil, errDuplicateObjectType
		}
		seen[objectType] = true

		level := repository.PermissionLevel(scope.Level)
		if level <= 0 || level&^repository.PermissionLevelAll != 0 {
			return nil, errInvalidPermissionLevel
		}

		out = append(out, repository.SingleRolePermission{
			ObjectType: repository.ObjectType(objectType),
			ObjectID:   uuid.Nil,
			UserID:     userId,
			Level:      level,
		})
	}

	return out, nil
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
