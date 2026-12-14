package permissions

import (
	"context"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// TestCanActorIntersectsAgentOwnerAndPolicy covers the enforcement order:
// scope, owner's current permissions, workspace cap, and the plain-RBAC branch
// used by management endpoints.
func TestCanActorIntersectsAgentOwnerAndPolicy(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	policy := repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID:          env.Workspace.ID,
		Enabled:              true,
		ExternalPolicy:       "allowlist",
		ForbiddenObjectTypes: []byte("[]"),
		ApprovalFloor:        []byte("[]"),
		PoolLimit:            1000,
		PeriodStart:          pgtype.Date{Time: time.Now(), Valid: true},
	}
	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, policy); err != nil {
		t.Fatalf("policy: %v", err)
	}

	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: uuid.Must(uuid.NewV7()), UserID: env.User.ID, WorkspaceID: env.Workspace.ID,
		ObjectType: repository.TaskObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelRead,
	}); err != nil {
		t.Fatalf("owner read: %v", err)
	}

	agent, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.Must(uuid.NewV7()), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "builtin", Name: "CanActor agent", ApprovalPolicy: "ask",
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agent.ID, ObjectType: string(repository.TaskObjectType), Level: int32(repository.PermissionLevelAll),
	}); err != nil {
		t.Fatalf("agent scope: %v", err)
	}
	agentID := agent.ID
	agentActor := Actor{UserID: env.User.ID, WorkspaceID: env.Workspace.ID, AgentID: &agentID}

	// management endpoints use the user's own RBAC
	if reason, err := CanActor(ctx, Actor{UserID: env.User.ID, WorkspaceID: env.Workspace.ID}, repository.TaskObjectType, uuid.Nil, repository.PermissionLevelRead); err != nil || reason != ReasonAllowed {
		t.Fatalf("management read = %s (%v), want allowed", reason, err)
	}
	if reason, _ := CanActor(ctx, Actor{UserID: env.User.ID, WorkspaceID: env.Workspace.ID}, repository.TaskObjectType, uuid.Nil, repository.PermissionLevelUpdate); reason != ReasonNotOwner {
		t.Fatalf("management update = %s, want not_owner", reason)
	}

	// the agent is bounded by the owner's current permissions
	if reason, err := CanActor(ctx, agentActor, repository.TaskObjectType, uuid.Nil, repository.PermissionLevelUpdate); err != nil || reason != ReasonOwnerLostPermission {
		t.Fatalf("owner-bounded = %s (%v), want owner_lost_permission", reason, err)
	}
	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: uuid.Must(uuid.NewV7()), UserID: env.User.ID, WorkspaceID: env.Workspace.ID,
		ObjectType: repository.TaskObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelUpdate,
	}); err != nil {
		t.Fatalf("owner update: %v", err)
	}
	if reason, err := CanActor(ctx, agentActor, repository.TaskObjectType, uuid.Nil, repository.PermissionLevelUpdate); err != nil || reason != ReasonAllowed {
		t.Fatalf("after grant = %s (%v), want allowed", reason, err)
	}

	// scope still narrows below the owner
	if err := env.Queries.DeleteAgentScopes(ctx, agent.ID); err != nil {
		t.Fatalf("clear scopes: %v", err)
	}
	if err := env.Queries.AddAgentScope(ctx, repository.AddAgentScopeParams{
		AgentID: agent.ID, ObjectType: string(repository.TaskObjectType), Level: int32(repository.PermissionLevelRead),
	}); err != nil {
		t.Fatalf("narrow scope: %v", err)
	}
	if reason, _ := CanActor(ctx, agentActor, repository.TaskObjectType, uuid.Nil, repository.PermissionLevelUpdate); reason != ReasonOutOfScope {
		t.Fatalf("narrowed = %s, want out_of_scope", reason)
	}

	// workspace cap wins over both
	policy.ForbiddenObjectTypes = []byte(`["task"]`)
	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, policy); err != nil {
		t.Fatalf("cap policy: %v", err)
	}
	if reason, _ := CanActor(ctx, agentActor, repository.TaskObjectType, uuid.Nil, repository.PermissionLevelRead); reason != ReasonWorkspaceCap {
		t.Fatalf("capped = %s, want workspace_cap", reason)
	}
}
