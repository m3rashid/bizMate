package utils

import (
	"testing"
	"time"
)

func TestVerificationEmailThrottleBlocksRepeats(t *testing.T) {
	email := "victim@example.com"

	if !AllowVerificationEmail(email) {
		t.Fatal("first verification email must be allowed")
	}

	if AllowVerificationEmail(email) {
		t.Fatal("second verification email within the cooldown must be blocked")
	}
}

func TestVerificationEmailThrottleIsCaseInsensitive(t *testing.T) {
	if !AllowVerificationEmail("Mixed@Example.com") {
		t.Fatal("first verification email must be allowed")
	}

	if AllowVerificationEmail("mixed@example.com") {
		t.Fatal("cooldown must be keyed by lowercased email")
	}
}

func TestVerificationEmailThrottleAllowsAfterCooldown(t *testing.T) {
	email := "expired@example.com"
	if !AllowVerificationEmail(email) {
		t.Fatal("first verification email must be allowed")
	}

	verificationEmailSends.Lock()
	verificationEmailSends.m[email] = time.Now().Add(-verificationEmailCooldown)
	verificationEmailSends.Unlock()

	if !AllowVerificationEmail(email) {
		t.Fatal("verification email must be allowed once the cooldown expired")
	}
}
