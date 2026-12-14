package auth

import (
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

var localWorkspacesCache *utils.LocalCache[string, repository.Workspace] = utils.NewLocalCache[string, repository.Workspace](
	"workspaces",
	100,
	30*time.Minute,
	nil,
)

func addWorkSpaceToCache(workspace repository.Workspace) {
	localWorkspacesCache.Set(workspace.ID.String(), workspace)
}

func getWorkSpaceFromCache(workspaceID uuid.UUID) (repository.Workspace, bool) {
	return localWorkspacesCache.Get(workspaceID.String())
}

var localUsersCache *utils.LocalCache[string, repository.User] = utils.NewLocalCache[string, repository.User](
	"users",
	1000,
	30*time.Minute,
	nil,
)

func addUserToCache(user repository.User) {
	localUsersCache.Set(user.ID.String(), user)
}

func getUserFromCache(userID uuid.UUID) (repository.User, bool) {
	return localUsersCache.Get(userID.String())
}

func removeWorkSpaceFromCache(workspaceID uuid.UUID) {
	localWorkspacesCache.Delete(workspaceID.String())
}
