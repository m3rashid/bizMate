package utils

import (
	"fmt"
	"testing"
	"time"
)

func TestPasswordResetThrottleBlocksRepeats(t *testing.T) {
	email := "victim@example.com"

	if !AllowPasswordResetEmail(email) {
		t.Fatal("first reset email must be allowed")
	}

	if AllowPasswordResetEmail(email) {
		t.Fatal("second reset email within the cooldown must be blocked")
	}
}

func TestPasswordResetThrottleIsCaseInsensitive(t *testing.T) {
	if !AllowPasswordResetEmail("Mixed@Example.com") {
		t.Fatal("first reset email must be allowed")
	}

	if AllowPasswordResetEmail("mixed@example.com") {
		t.Fatal("cooldown must be keyed by lowercased email")
	}
}

func TestPasswordResetThrottleAllowsAfterCooldown(t *testing.T) {
	email := "expired@example.com"
	if !AllowPasswordResetEmail(email) {
		t.Fatal("first reset email must be allowed")
	}

	passwordResetSends.Lock()
	passwordResetSends.m[email] = time.Now().Add(-passwordResetCooldown)
	passwordResetSends.Unlock()

	if !AllowPasswordResetEmail(email) {
		t.Fatal("reset email must be allowed once the cooldown expired")
	}
}

func TestPasswordResetThrottleMapStaysBounded(t *testing.T) {
	passwordResetSends.Lock()
	passwordResetSends.m = map[string]time.Time{}
	passwordResetSends.Unlock()
	t.Cleanup(func() {
		passwordResetSends.Lock()
		passwordResetSends.m = map[string]time.Time{}
		passwordResetSends.Unlock()
	})

	for i := 0; i < passwordResetMapLimit; i++ {
		if !AllowPasswordResetEmail(fmt.Sprintf("burst-%d@example.com", i)) {
			t.Fatalf("distinct email %d must be allowed", i)
		}
	}

	// at the cap a new email must be accepted by evicting one entry, not by
	// rejecting it or by scanning the whole map
	if !AllowPasswordResetEmail("at-cap@example.com") {
		t.Fatal("a new email at the cap must still be allowed")
	}
	if AllowPasswordResetEmail("at-cap@example.com") {
		t.Fatal("cooldown must still block repeats at the cap")
	}

	passwordResetSends.Lock()
	size := len(passwordResetSends.m)
	passwordResetSends.Unlock()
	if size > passwordResetMapLimit {
		t.Fatalf("map grew past the cap: %d > %d", size, passwordResetMapLimit)
	}
}
