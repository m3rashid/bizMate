package authn

import (
	"strings"
	"time"
)

// shortcut: without REDIS_URL this is an in-memory per-instance cooldown (hard cap, reset on restart); Redis shares it.

const (
	emailCooldown         = time.Minute
	emailCooldownMapLimit = 10_000
)

var emailCooldowns = NewCooldown(emailCooldownMapLimit)

func emailCooldownKey(kind, email string) string {
	return "cooldown:" + kind + ":" + strings.ToLower(email)
}

func allowEmailCooldown(kind, email string) bool {
	return emailCooldowns.Allow(emailCooldownKey(kind, email), emailCooldown)
}

// AllowVerificationEmail claims the send slot; tracking every email, existing or not, prevents account enumeration.
func AllowVerificationEmail(email string) bool {
	return allowEmailCooldown("verification-email", email)
}

// AllowPasswordResetEmail claims the send slot; tracking every email, existing or not, prevents account enumeration.
func AllowPasswordResetEmail(email string) bool { return allowEmailCooldown("password-reset", email) }

// AllowInviteEmail claims the send slot and reports whether an invitation email should be sent now.
func AllowInviteEmail(email string) bool { return allowEmailCooldown("invite-email", email) }
