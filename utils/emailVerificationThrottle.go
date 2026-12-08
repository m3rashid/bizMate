package utils

import (
	"strings"
	"sync"
	"time"
)

// shortcut: in-memory per-instance cooldown with a hard cap (one entry is
// evicted when full) and reset on restart; move to redis when the app scales past one instance
const (
	verificationEmailCooldown = time.Minute
	verificationEmailMapLimit = 10_000
)

var verificationEmailSends = struct {
	sync.Mutex
	m map[string]time.Time
}{m: map[string]time.Time{}}

// AllowVerificationEmail claims the send slot for this email and reports
// whether a verification email should be sent. Every email is tracked,
// existing or not, so the cooldown cannot be used to enumerate accounts.
func AllowVerificationEmail(email string) bool {
	verificationEmailSends.Lock()
	defer verificationEmailSends.Unlock()

	now := time.Now()
	key := strings.ToLower(email)

	sentAt, tracked := verificationEmailSends.m[key]
	if tracked && now.Before(sentAt.Add(verificationEmailCooldown)) {
		return false
	}

	// hard cap: evict one entry instead of scanning the whole map. The
	// evicted key only loses its cooldown, so the worst case is one extra email.
	if !tracked {
		for len(verificationEmailSends.m) >= verificationEmailMapLimit {
			for k := range verificationEmailSends.m {
				delete(verificationEmailSends.m, k)
				break
			}
		}
	}

	verificationEmailSends.m[key] = now
	return true
}
