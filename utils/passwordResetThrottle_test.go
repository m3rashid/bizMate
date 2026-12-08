package utils

import (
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
