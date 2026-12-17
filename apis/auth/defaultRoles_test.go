package auth

import (
	"testing"

	"bizMate/repository"
	"bizMate/services/roles"
)

func permissionsOf(role defaultRole) map[repository.ObjectType]repository.PermissionLevel {
	levels := map[repository.ObjectType]repository.PermissionLevel{}
	for _, permission := range role.permissions {
		levels[permission.ObjectType] |= permission.Level
	}
	return levels
}

func TestDefaultRolesExplainThemselves(t *testing.T) {
	defaults := defaultRoles()
	if len(defaults) != 4 {
		t.Fatalf("expected 4 default roles, got %d", len(defaults))
	}

	byName := map[string]defaultRole{}
	for _, role := range defaults {
		byName[role.name] = role
	}

	owner, ok := byName[defaultOwnerRoleName]
	if !ok {
		t.Fatal("missing Owner role")
	}
	if got := permissionsOf(owner)[repository.WorkspaceObjectType]; got&repository.PermissionLevelAdmin == 0 {
		t.Fatalf("Owner must hold workspace admin, got level %d", got)
	}

	member, ok := byName[roles.DefaultMemberRoleName]
	if !ok {
		t.Fatal("missing Member role")
	}
	if len(member.permissions) != len(roles.DefaultMemberRolePermissions()) {
		t.Fatalf("Member must match the role invitees receive: %d permissions, want %d", len(member.permissions), len(roles.DefaultMemberRolePermissions()))
	}

	viewer, ok := byName[defaultViewerRoleName]
	if !ok {
		t.Fatal("missing Viewer role")
	}
	viewerPermissions := permissionsOf(viewer)
	if viewerPermissions[repository.UserObjectType] != 0 || viewerPermissions[repository.RoleObjectType] != 0 {
		t.Fatal("Viewer must not manage users or roles")
	}
	if viewerPermissions[repository.FormObjectType]&repository.PermissionLevelRead == 0 {
		t.Fatal("Viewer must be able to read forms")
	}
	if viewerPermissions[repository.TaskObjectType]&repository.PermissionLevelRead == 0 {
		t.Fatal("Viewer must be able to read tasks")
	}
	if viewerPermissions[repository.ProjectObjectType]&repository.PermissionLevelRead == 0 {
		t.Fatal("Viewer must be able to read projects")
	}
	if viewerPermissions[repository.WorkflowObjectType]&repository.PermissionLevelRead == 0 {
		t.Fatal("Viewer must be able to read workflows")
	}
	if viewerPermissions[repository.AgentObjectType]&repository.PermissionLevelRead == 0 {
		t.Fatal("Viewer must be able to read agents")
	}

	admin, ok := byName[defaultAdminRoleName]
	if !ok {
		t.Fatal("missing Admin role")
	}
	adminPermissions := permissionsOf(admin)
	if adminPermissions[repository.WorkspaceObjectType]&repository.PermissionLevelAdmin != 0 {
		t.Fatal("Admin must not be a workspace admin; that is the Owner")
	}
	if adminPermissions[repository.FormObjectType]&repository.PermissionLevelDelete == 0 {
		t.Fatal("Admin must be able to delete forms")
	}
	if adminPermissions[repository.WorkflowObjectType]&repository.PermissionLevelDelete == 0 {
		t.Fatal("Admin must be able to delete workflows")
	}
	if adminPermissions[repository.AgentObjectType]&repository.PermissionLevelUpdate == 0 {
		t.Fatal("Admin must be able to update agents")
	}
}
