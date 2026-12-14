package auth

import (
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

// Workspaces are not cached: an instance-local copy kept reporting deleted
// workspaces as valid for up to 30 minutes on every other instance, and the
// lookup it saved is one indexed query.

// Users are cached only briefly: instance-local entries are not invalidated by
// updates handled elsewhere, so a short TTL bounds how long instances disagree.
const localUserCacheTTL = time.Minute

var localUsersCache *utils.LocalCache[string, repository.User] = utils.NewLocalCache[string, repository.User](
	"users",
	1000,
	localUserCacheTTL,
	nil,
)

func addUserToCache(user repository.User) {
	localUsersCache.Set(user.ID.String(), user)
}

func getUserFromCache(userID uuid.UUID) (repository.User, bool) {
	return localUsersCache.Get(userID.String())
}
