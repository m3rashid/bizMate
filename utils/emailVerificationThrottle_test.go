package utils

import (
	"fmt"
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

func TestVerificationEmailThrottleMapStaysBounded(t *testing.T) {
	verificationEmailSends.Lock()
	verificationEmailSends.m = map[string]time.Time{}
	verificationEmailSends.Unlock()
	t.Cleanup(func() {
		verificationEmailSends.Lock()
		verificationEmailSends.m = map[string]time.Time{}
		verificationEmailSends.Unlock()
	})

	for i := 0; i < verificationEmailMapLimit; i++ {
		if !AllowVerificationEmail(fmt.Sprintf("burst-%d@example.com", i)) {
			t.Fatalf("distinct email %d must be allowed", i)
		}
	}

	// at the cap a new email must be accepted by evicting one entry, not by
	// rejecting it or by scanning the whole map
	if !AllowVerificationEmail("at-cap@example.com") {
		t.Fatal("a new email at the cap must still be allowed")
	}
	if AllowVerificationEmail("at-cap@example.com") {
		t.Fatal("cooldown must still block repeats at the cap")
	}

	verificationEmailSends.Lock()
	size := len(verificationEmailSends.m)
	verificationEmailSends.Unlock()
	if size > verificationEmailMapLimit {
		t.Fatalf("map grew past the cap: %d > %d", size, verificationEmailMapLimit)
	}
}
