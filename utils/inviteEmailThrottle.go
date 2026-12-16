package utils

import (
	"strings"
	"time"
)

// shortcut: like the verification cooldown, this is in-memory per instance
// unless REDIS_URL is configured; one entry is enough to stop repeat sends.

const inviteEmailCooldown = time.Minute

var inviteEmailSends = NewCooldown(verificationEmailMapLimit)

func inviteThrottleKey(email string) string {
	return "cooldown:invite-email:" + strings.ToLower(email)
}

// AllowInviteEmail claims the send slot for this email and reports whether an
// invitation email should be sent now.
func AllowInviteEmail(email string) bool {
	return inviteEmailSends.Allow(inviteThrottleKey(email), inviteEmailCooldown)
}
