package utils

import (
	"strings"
	"time"
)

// shortcut: without REDIS_URL this is an in-memory per-instance cooldown with a
// hard cap (one entry evicted when full) and reset on restart, which is correct
// for one API instance; with Redis configured it is shared across instances.

const (
	passwordResetCooldown = time.Minute
	passwordResetMapLimit = 10_000
)

var passwordResetSends = NewCooldown(passwordResetMapLimit)

func passwordResetThrottleKey(email string) string {
	return "cooldown:password-reset:" + strings.ToLower(email)
}

// AllowPasswordResetEmail claims the send slot for this email and reports
// whether a reset email should be sent. Every email is tracked, existing or
// not, so the cooldown cannot be used to enumerate accounts.
func AllowPasswordResetEmail(email string) bool {
	return passwordResetSends.Allow(passwordResetThrottleKey(email), passwordResetCooldown)
}
