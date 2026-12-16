package utils

import (
	"strings"
	"time"
)

// shortcut: without REDIS_URL this is an in-memory per-instance cooldown (hard cap, reset on restart); Redis shares it.

const (
	passwordResetCooldown = time.Minute
	passwordResetMapLimit = 10_000
)

var passwordResetSends = NewCooldown(passwordResetMapLimit)

func passwordResetThrottleKey(email string) string {
	return "cooldown:password-reset:" + strings.ToLower(email)
}

// AllowPasswordResetEmail claims the send slot; tracking every email, existing or not, prevents account enumeration.
func AllowPasswordResetEmail(email string) bool {
	return passwordResetSends.Allow(passwordResetThrottleKey(email), passwordResetCooldown)
}
