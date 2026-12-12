// Package permissions holds the permission logic shared by HTTP handlers and
// background workers. It must not import fiber: the workflow worker links it.
package permissions

import (
	"context"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

// GetUserPermissions returns the effective permission set of a user in a
// workspace: their role permissions plus bare grants.
func GetUserPermissions(ctx context.Context, userId uuid.UUID, workspaceId uuid.UUID) (repository.RolePermissions, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, err
	}

	queries := repository.New(pgConn)
	roles, err := queries.GetRolesByUserId(ctx, repository.GetRolesByUserIdParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return nil, err
	}

	barePermissions, err := queries.GetUserBarePermissions(ctx, repository.GetUserBarePermissionsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return nil, err
	}

	permissions := repository.RolePermissions{}
	for _, barePermission := range barePermissions {
		permissions = append(permissions, repository.SingleRolePermission{
			ObjectType: barePermission.ObjectType,
			ObjectID:   barePermission.ObjectID,
			UserID:     barePermission.UserID,
			Level:      barePermission.Level,
		})
	}
	for _, role := range roles {
		permissions = append(permissions, role.Permissions...)
	}
	return permissions, nil
}

// grantableLevels are the individually assignable permission bits.
var grantableLevels = []repository.PermissionLevel{
	repository.PermissionLevelRead,
	repository.PermissionLevelCreate,
	repository.PermissionLevelUpdate,
	repository.PermissionLevelDelete,
	repository.PermissionLevelExport,
	repository.PermissionLevelAdmin,
}

// CanGrantPermissions reports whether every requested permission is covered by
// the grantor's own held permissions - nobody may mint a grant they do not hold
// themselves. A workspace-admin grant covers everything.
func CanGrantPermissions(held, requested repository.RolePermissions) bool {
	workspaceAdmin := false
	for _, permission := range held {
		if permission.ObjectID == uuid.Nil &&
			permission.ObjectType == repository.WorkspaceObjectType &&
			permission.Level&repository.PermissionLevelAdmin != 0 {
			workspaceAdmin = true
			break
		}
	}

	for _, request := range requested {
		if request.ObjectID != uuid.Nil {
			return false // scoped grants are not supported anywhere else either
		}
		if workspaceAdmin {
			continue
		}
		// a combined level (e.g. create|update) requires holding every bit of it
		for _, level := range grantableLevels {
			if request.Level&level != 0 && !holdsLevel(held, request.ObjectType, level) {
				return false
			}
		}
	}
	return true
}

func holdsLevel(held repository.RolePermissions, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	for _, permission := range held {
		if permission.ObjectID == uuid.Nil &&
			permission.ObjectType == objectType &&
			permission.Level&level != 0 {
			return true
		}
	}
	return false
}
