package authn

import (
	"testing"
	"time"
)

func TestInviteEmailThrottleBlocksRepeats(t *testing.T) {
	email := "invitee@example.com"

	if !AllowInviteEmail(email) {
		t.Fatal("first invite email must be allowed")
	}

	if AllowInviteEmail(email) {
		t.Fatal("second invite email within the cooldown must be blocked")
	}
}

func TestInviteEmailThrottleAllowsAfterCooldown(t *testing.T) {
	email := "invite-expired@example.com"
	if !AllowInviteEmail(email) {
		t.Fatal("first invite email must be allowed")
	}

	inviteEmailSends.mu.Lock()
	inviteEmailSends.items[inviteThrottleKey(email)] = time.Now().Add(-inviteEmailCooldown)
	inviteEmailSends.mu.Unlock()

	if !AllowInviteEmail(email) {
		t.Fatal("invite email must be allowed once the cooldown expired")
	}
}
