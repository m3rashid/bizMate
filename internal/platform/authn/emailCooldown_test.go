package authn

import (
	"fmt"
	"testing"
	"time"
)

var emailThrottles = []struct {
	name  string
	kind  string
	allow func(string) bool
}{
	{"verification", "verification-email", AllowVerificationEmail},
	{"password-reset", "password-reset", AllowPasswordResetEmail},
	{"invite", "invite-email", AllowInviteEmail},
}

func resetEmailCooldowns(t *testing.T) {
	t.Helper()
	emailCooldowns.mu.Lock()
	emailCooldowns.items = map[string]time.Time{}
	emailCooldowns.mu.Unlock()
	t.Cleanup(func() {
		emailCooldowns.mu.Lock()
		emailCooldowns.items = map[string]time.Time{}
		emailCooldowns.mu.Unlock()
	})
}

func TestEmailThrottlesBlockRepeats(t *testing.T) {
	for _, throttle := range emailThrottles {
		t.Run(throttle.name, func(t *testing.T) {
			email := "victim@example.com"
			if !throttle.allow(email) {
				t.Fatal("first email must be allowed")
			}
			if throttle.allow(email) {
				t.Fatal("second email within the cooldown must be blocked")
			}
		})
	}
}

func TestEmailThrottlesAreCaseInsensitive(t *testing.T) {
	for _, throttle := range emailThrottles {
		t.Run(throttle.name, func(t *testing.T) {
			if !throttle.allow("Mixed@Example.com") {
				t.Fatal("first email must be allowed")
			}
			if throttle.allow("mixed@example.com") {
				t.Fatal("cooldown must be keyed by lowercased email")
			}
		})
	}
}

func TestEmailThrottlesAreIndependentPerKind(t *testing.T) {
	email := "shared@example.com"
	if !AllowVerificationEmail(email) {
		t.Fatal("verification email must be allowed")
	}
	if !AllowPasswordResetEmail(email) {
		t.Fatal("a reset email must not be blocked by the verification cooldown")
	}
	if !AllowInviteEmail(email) {
		t.Fatal("an invite email must not be blocked by another cooldown")
	}
}

func TestEmailThrottlesAllowAfterCooldown(t *testing.T) {
	for _, throttle := range emailThrottles {
		t.Run(throttle.name, func(t *testing.T) {
			email := "expired@example.com"
			if !throttle.allow(email) {
				t.Fatal("first email must be allowed")
			}

			emailCooldowns.mu.Lock()
			emailCooldowns.items[emailCooldownKey(throttle.kind, email)] = time.Now().Add(-emailCooldown)
			emailCooldowns.mu.Unlock()

			if !throttle.allow(email) {
				t.Fatal("email must be allowed once the cooldown expired")
			}
		})
	}
}

func TestEmailThrottleMapStaysBounded(t *testing.T) {
	resetEmailCooldowns(t)

	for i := 0; i < emailCooldownMapLimit; i++ {
		if !AllowVerificationEmail(fmt.Sprintf("burst-%d@example.com", i)) {
			t.Fatalf("distinct email %d must be allowed", i)
		}
	}

	// at the cap a new email must be accepted by evicting one entry, not by rejecting it or by scanning the whole map
	if !AllowVerificationEmail("at-cap@example.com") {
		t.Fatal("a new email at the cap must still be allowed")
	}
	if AllowVerificationEmail("at-cap@example.com") {
		t.Fatal("cooldown must still block repeats at the cap")
	}

	if size := emailCooldowns.Len(); size > emailCooldownMapLimit {
		t.Fatalf("map grew past the cap: %d > %d", size, emailCooldownMapLimit)
	}
}
