package utils

import (
	"strings"
	"sync"
	"time"
)

// shortcut: in-memory per-instance throttle, resets on restart; move to redis when the app scales past one instance
const (
	loginMaxFailedAttempts = 5
	loginLockDuration      = 15 * time.Minute
	loginAttemptMapLimit   = 10_000
)

type loginAttempt struct {
	failures int
	lockedTo time.Time
}

var loginAttempts = struct {
	sync.Mutex
	m map[string]*loginAttempt
}{m: map[string]*loginAttempt{}}

// IsLoginLocked reports whether this email is temporarily locked after repeated
// failures. Locking every email (existing or not) is deliberate: it prevents
// account enumeration through the throttle response.
func IsLoginLocked(email string) bool {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	a, ok := loginAttempts.m[strings.ToLower(email)]
	return ok && time.Now().Before(a.lockedTo)
}

func RecordLoginFailure(email string) {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	// opportunistic sweep so attacker-spammed keys cannot grow the map unbounded
	if len(loginAttempts.m) >= loginAttemptMapLimit {
		now := time.Now()
		for k, a := range loginAttempts.m {
			if now.After(a.lockedTo) {
				delete(loginAttempts.m, k)
			}
		}
	}

	key := strings.ToLower(email)
	a := loginAttempts.m[key]
	if a == nil {
		a = &loginAttempt{}
		loginAttempts.m[key] = a
	}
	a.failures++
	if a.failures >= loginMaxFailedAttempts {
		a.lockedTo = time.Now().Add(loginLockDuration)
		a.failures = 0
	}
}

func RecordLoginSuccess(email string) {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	delete(loginAttempts.m, strings.ToLower(email))
}
