package auth

import (
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

// Workspaces are not cached: stale copies reported deleted workspaces as valid for 30 minutes on other instances.

// Users are cached briefly: instance-local entries miss updates from elsewhere, so a short TTL bounds disagreement.
const localUserCacheTTL = time.Minute

var localUsersCache *dbx.LocalCache[string, repository.User] = dbx.NewLocalCache[string, repository.User](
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
