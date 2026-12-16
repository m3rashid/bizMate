package utils

import (
	"strings"
	"time"
)

// shortcut: without REDIS_URL this is an in-memory per-instance cooldown (hard cap, reset on restart); Redis shares it.

const (
	verificationEmailCooldown = time.Minute
	verificationEmailMapLimit = 10_000
)

var verificationEmailSends = NewCooldown(verificationEmailMapLimit)

func verificationThrottleKey(email string) string {
	return "cooldown:verification-email:" + strings.ToLower(email)
}

// AllowVerificationEmail claims the send slot; tracking every email, existing or not, prevents account enumeration.
func AllowVerificationEmail(email string) bool {
	return verificationEmailSends.Allow(verificationThrottleKey(email), verificationEmailCooldown)
}
