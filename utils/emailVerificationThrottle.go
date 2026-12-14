package utils

import (
	"strings"
	"time"
)

// shortcut: without REDIS_URL this is an in-memory per-instance cooldown with a
// hard cap (one entry evicted when full) and reset on restart, which is correct
// for one API instance; with Redis configured it is shared across instances.

const (
	verificationEmailCooldown = time.Minute
	verificationEmailMapLimit = 10_000
)

var verificationEmailSends = NewCooldown(verificationEmailMapLimit)

func verificationThrottleKey(email string) string {
	return "cooldown:verification-email:" + strings.ToLower(email)
}

// AllowVerificationEmail claims the send slot for this email and reports
// whether a verification email should be sent. Every email is tracked,
// existing or not, so the cooldown cannot be used to enumerate accounts.
func AllowVerificationEmail(email string) bool {
	return verificationEmailSends.Allow(verificationThrottleKey(email), verificationEmailCooldown)
}
