package utils

import (
	"strings"
	"sync"
	"time"
)

// shortcut: in-memory per-instance cooldown with a hard cap (one entry is
// evicted when full) and reset on restart; move to redis when the app scales past one instance
const (
	passwordResetCooldown = time.Minute
	passwordResetMapLimit = 10_000
)

var passwordResetSends = struct {
	sync.Mutex
	m map[string]time.Time
}{m: map[string]time.Time{}}

// AllowPasswordResetEmail claims the send slot for this email and reports
// whether a reset email should be sent. Every email is tracked, existing or
// not, so the cooldown cannot be used to enumerate accounts.
func AllowPasswordResetEmail(email string) bool {
	passwordResetSends.Lock()
	defer passwordResetSends.Unlock()

	now := time.Now()
	key := strings.ToLower(email)

	sentAt, tracked := passwordResetSends.m[key]
	if tracked && now.Before(sentAt.Add(passwordResetCooldown)) {
		return false
	}

	// hard cap: evict one entry instead of scanning the whole map. The
	// evicted key only loses its cooldown, so the worst case is one extra email.
	if !tracked {
		for len(passwordResetSends.m) >= passwordResetMapLimit {
			for k := range passwordResetSends.m {
				delete(passwordResetSends.m, k)
				break
			}
		}
	}

	passwordResetSends.m[key] = now
	return true
}
