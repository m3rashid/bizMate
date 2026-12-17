package authn

import (
	"strings"
	"time"
)

// shortcut: like the verification cooldown, in-memory per instance unless REDIS_URL is set; one entry stops repeat sends.

const inviteEmailCooldown = time.Minute

var inviteEmailSends = NewCooldown(verificationEmailMapLimit)

func inviteThrottleKey(email string) string {
	return "cooldown:invite-email:" + strings.ToLower(email)
}

// AllowInviteEmail claims the send slot and reports whether an invitation email should be sent now.
func AllowInviteEmail(email string) bool {
	return inviteEmailSends.Allow(inviteThrottleKey(email), inviteEmailCooldown)
}
