package utils

import (
	"strings"
	"sync"
	"time"
)

// shortcut: in-memory per-instance cooldown, resets on restart; move to redis when the app scales past one instance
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

	// opportunistic sweep so attacker-spammed keys cannot grow the map unbounded
	if len(passwordResetSends.m) >= passwordResetMapLimit {
		for k, sentAt := range passwordResetSends.m {
			if now.After(sentAt.Add(passwordResetCooldown)) {
				delete(passwordResetSends.m, k)
			}
		}
	}

	key := strings.ToLower(email)
	if sentAt, ok := passwordResetSends.m[key]; ok && now.Before(sentAt.Add(passwordResetCooldown)) {
		return false
	}
	passwordResetSends.m[key] = now
	return true
}
