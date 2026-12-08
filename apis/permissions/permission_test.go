package permissions

import (
	"bizMate/repository"
	"testing"

	"github.com/google/uuid"
)

func TestPermissionMatchesRequiresWorkspaceWideGrant(t *testing.T) {
	permission := repository.SingleRolePermission{
		ObjectType: repository.FormObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelRead,
	}
	if !permissionMatches(permission, repository.FormObjectType, repository.PermissionLevelRead) {
		t.Fatal("workspace-wide read grant should match")
	}

	permission.ObjectID = uuid.New()
	if permissionMatches(permission, repository.FormObjectType, repository.PermissionLevelRead) {
		t.Fatal("object-specific grant must not become workspace-wide")
	}
}

func TestHasObjectScopedPermissions(t *testing.T) {
	if hasObjectScopedPermissions(repository.RolePermissions{{ObjectID: uuid.Nil}}) {
		t.Fatal("nil object id is a workspace-wide grant")
	}
	if !hasObjectScopedPermissions(repository.RolePermissions{{ObjectID: uuid.New()}}) {
		t.Fatal("non-nil object id must be rejected until scoped checks are supported")
	}
}

func TestCanGrantPermissions(t *testing.T) {
	// the exact escalation from the audit: a bare permission-creator must not
	// be able to mint a workspace-admin grant for themselves or anyone else
	permissionCreatorOnly := repository.RolePermissions{{
		ObjectType: repository.PermissionObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate,
	}}
	if CanGrantPermissions(permissionCreatorOnly, repository.RolePermissions{{
		ObjectType: repository.WorkspaceObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelAdmin,
	}}) {
		t.Fatal("permission-create holder must not be able to grant workspace admin")
	}

	// delegation within held powers is allowed
	if !CanGrantPermissions(permissionCreatorOnly, repository.RolePermissions{{
		ObjectType: repository.PermissionObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate,
	}}) {
		t.Fatal("granting exactly what the caller holds must be allowed")
	}

	// combined levels require holding every bit
	formCreatorOnly := repository.RolePermissions{{
		ObjectType: repository.FormObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate,
	}}
	if CanGrantPermissions(formCreatorOnly, repository.RolePermissions{{
		ObjectType: repository.FormObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate | repository.PermissionLevelUpdate,
	}}) {
		t.Fatal("holding only create must not allow granting create|update")
	}

	// workspace admins cover everything
	workspaceAdmin := append(formCreatorOnly, repository.SingleRolePermission{
		ObjectType: repository.WorkspaceObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelAdmin,
	})
	if !CanGrantPermissions(workspaceAdmin, repository.RolePermissions{{
		ObjectType: repository.CalendarEventObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelAll,
	}}) {
		t.Fatal("workspace admin must be able to grant any level")
	}

	// object-scoped requests are refused outright
	if CanGrantPermissions(workspaceAdmin, repository.RolePermissions{{ObjectID: uuid.New()}}) {
		t.Fatal("object-scoped grants are not supported and must be refused")
	}
}
