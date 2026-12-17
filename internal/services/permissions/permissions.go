// Package permissions is the permission logic shared by HTTP handlers and workers; it must not import fiber.
package permissions

import (
	"context"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

// A short instance-local cache saves two queries per call; entries drop on grant change and expire, bounding staleness.
const permissionCacheTTL = 15 * time.Second

var permissionCache = dbx.NewLocalCache[string, repository.RolePermissions]("permissions", 1000, permissionCacheTTL, nil)

func permissionCacheKey(userId, workspaceId uuid.UUID) string {
	return userId.String() + ":" + workspaceId.String()
}

// InvalidateUserPermissions drops the cached set after a role or grant change.
func InvalidateUserPermissions(userId, workspaceId uuid.UUID) {
	permissionCache.Delete(permissionCacheKey(userId, workspaceId))
}

// GetUserPermissions returns a user's effective permissions (roles plus bare grants), cached for the HTTP hot path.
func GetUserPermissions(ctx context.Context, userId uuid.UUID, workspaceId uuid.UUID) (repository.RolePermissions, error) {
	return getUserPermissions(ctx, userId, workspaceId, true)
}

// GetUserPermissionsUncached reads the database: agent decisions must see a role change on the next action (TRD D11).
func GetUserPermissionsUncached(ctx context.Context, userId uuid.UUID, workspaceId uuid.UUID) (repository.RolePermissions, error) {
	return getUserPermissions(ctx, userId, workspaceId, false)
}

func getUserPermissions(ctx context.Context, userId uuid.UUID, workspaceId uuid.UUID, cached bool) (repository.RolePermissions, error) {
	cacheKey := permissionCacheKey(userId, workspaceId)
	if cached {
		if entry, ok := permissionCache.Get(cacheKey); ok {
			return entry, nil
		}
	}

	pgConn, err := dbx.GetPostgresDB()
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
	if cached {
		permissionCache.Set(cacheKey, permissions)
	}
	return permissions, nil
}

// Allows reports whether held permissions grant level on objectType. Only workspace-scoped grants
// count, and a workspace admin grant allows everything. Levels are bitmasks, so holding any
// requested bit is enough - the admin shortcut follows the same rule.
func Allows(held repository.RolePermissions, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	for _, permission := range held {
		if permission.ObjectID != uuid.Nil {
			continue
		}
		if permission.ObjectType == repository.WorkspaceObjectType && permission.Level&repository.PermissionLevelAdmin != 0 {
			return true
		}
		if permission.ObjectType == objectType && permission.Level&level != 0 {
			return true
		}
	}
	return false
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

// CanGrantPermissions reports whether the grantor holds every requested permission: nobody may mint a grant they lack.
func CanGrantPermissions(held, requested repository.RolePermissions) bool {
	workspaceAdmin := Allows(held, repository.WorkspaceObjectType, repository.PermissionLevelAdmin)
	for _, request := range requested {
		if request.ObjectID != uuid.Nil {
			return false // scoped grants are not supported anywhere else either
		}
		if workspaceAdmin {
			continue
		}
		// a combined level (e.g. create|update) requires holding every bit of it
		for _, level := range grantableLevels {
			if request.Level&level != 0 && !Allows(held, request.ObjectType, level) {
				return false
			}
		}
	}
	return true
}
