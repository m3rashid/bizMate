package agents

import (
	"strconv"
	"strings"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// numericFromFloat builds a pgtype.Numeric for a JSON number:
// pgtype.Numeric.Scan only accepts a string, and a failed scan silently
// yields an invalid (NULL) value.
func numericFromFloat(value float64) (pgtype.Numeric, error) {
	out := pgtype.Numeric{}
	err := out.Scan(strconv.FormatFloat(value, 'f', -1, 64))
	return out, err
}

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

// knownObjectTypes mirrors repository.ObjectType constants; policy caps and
// approval floors are validated against it so a typo cannot silently disable a
// guardrail.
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

type agentScopeInput struct {
	ObjectType string `json:"object_type"`
	Level      int32  `json:"level"`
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

// requestedPermissions validates scope inputs and converts them into the role
// permission vocabulary, so the existing CanGrantPermissions rule can decide
// whether the owner is allowed to delegate them.
func requestedPermissions(scopes []agentScopeInput, userId uuid.UUID) (repository.RolePermissions, error) {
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
