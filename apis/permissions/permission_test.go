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
