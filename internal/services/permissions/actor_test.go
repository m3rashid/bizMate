package permissions

import (
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func TestEvaluate(t *testing.T) {
	formCreate := repository.SingleRolePermission{ObjectType: repository.FormObjectType, Level: repository.PermissionLevelCreate}
	workspaceAdmin := repository.SingleRolePermission{ObjectType: repository.WorkspaceObjectType, Level: repository.PermissionLevelAdmin}

	activeAgent := AgentAccess{
		OwnerID: uuid.New(),
		Status:  "active",
	}
	enabledPolicy := PolicyAccess{Enabled: true}

	tests := []struct {
		name       string
		agent      AgentAccess
		policy     PolicyAccess
		ownerPerms repository.RolePermissions
		objectType repository.ObjectType
		level      repository.PermissionLevel
		want       Reason
	}{
		{
			name:       "allowed when every layer holds",
			agent:      activeAgent,
			policy:     enabledPolicy,
			ownerPerms: repository.RolePermissions{formCreate},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonAllowed,
		},
		{
			name:       "owner level not held",
			agent:      activeAgent,
			policy:     enabledPolicy,
			ownerPerms: repository.RolePermissions{formCreate},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelDelete,
			want:       ReasonOwnerLostPermission,
		},
		{
			name:       "owner permission for another object type",
			agent:      activeAgent,
			policy:     enabledPolicy,
			ownerPerms: repository.RolePermissions{formCreate},
			objectType: repository.TaskObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonOwnerLostPermission,
		},
		{
			name:       "inactive agent",
			agent:      AgentAccess{Status: "paused"},
			policy:     enabledPolicy,
			ownerPerms: repository.RolePermissions{formCreate},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonAgentInactive,
		},
		{
			name:       "workspace disabled",
			agent:      activeAgent,
			policy:     PolicyAccess{Enabled: false},
			ownerPerms: repository.RolePermissions{formCreate},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonWorkspaceDisabled,
		},
		{
			name:       "workspace hard cap",
			agent:      activeAgent,
			policy:     PolicyAccess{Enabled: true, ForbiddenObjectTypes: []string{string(repository.FormObjectType)}},
			ownerPerms: repository.RolePermissions{formCreate},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonWorkspaceCap,
		},
		{
			name:       "owner lost the permission",
			agent:      activeAgent,
			policy:     enabledPolicy,
			ownerPerms: repository.RolePermissions{},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonOwnerLostPermission,
		},
		{
			name:       "workspace admin owner passes the owner check",
			agent:      activeAgent,
			policy:     enabledPolicy,
			ownerPerms: repository.RolePermissions{workspaceAdmin},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelUpdate,
			want:       ReasonAllowed,
		},
		{
			name:   "object-scoped owner grant is ignored",
			agent:  activeAgent,
			policy: enabledPolicy,
			ownerPerms: repository.RolePermissions{{
				ObjectType: repository.FormObjectType,
				ObjectID:   uuid.New(),
				Level:      repository.PermissionLevelCreate,
			}},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelCreate,
			want:       ReasonOwnerLostPermission,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Evaluate(tt.agent, tt.policy, tt.ownerPerms, tt.objectType, tt.level)
			if got != tt.want {
				t.Fatalf("Evaluate() = %q, want %q", got, tt.want)
			}
		})
	}
}
