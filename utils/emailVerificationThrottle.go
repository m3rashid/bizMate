package utils

import (
	"strings"
	"sync"
	"time"
)

// shortcut: in-memory per-instance cooldown, resets on restart; move to redis when the app scales past one instance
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

	// opportunistic sweep so attacker-spammed keys cannot grow the map unbounded
	if len(verificationEmailSends.m) >= verificationEmailMapLimit {
		for k, sentAt := range verificationEmailSends.m {
			if now.After(sentAt.Add(verificationEmailCooldown)) {
				delete(verificationEmailSends.m, k)
			}
		}
	}

	key := strings.ToLower(email)
	if sentAt, ok := verificationEmailSends.m[key]; ok && now.Before(sentAt.Add(verificationEmailCooldown)) {
		return false
	}
	verificationEmailSends.m[key] = now
	return true
}
