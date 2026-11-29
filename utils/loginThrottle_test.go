package utils

import "testing"

func TestLoginThrottleLocksAfterMaxFailures(t *testing.T) {
	email := "victim@example.com"

	if IsLoginLocked(email) {
		t.Fatal("fresh email must not be locked")
	}

	for i := 0; i < loginMaxFailedAttempts; i++ {
		RecordLoginFailure(email)
	}

	if !IsLoginLocked(email) {
		t.Fatal("email must be locked after max failed attempts")
	}

	RecordLoginSuccess(email)
	if IsLoginLocked(email) {
		t.Fatal("successful login must clear the lock")
	}
}

func TestLoginThrottleIsCaseInsensitive(t *testing.T) {
	for i := 0; i < loginMaxFailedAttempts; i++ {
		RecordLoginFailure("Mixed@Example.com")
	}

	if !IsLoginLocked("mixed@example.com") {
		t.Fatal("lock must be keyed by lowercased email")
	}

	RecordLoginSuccess("MIXED@example.com")
	if IsLoginLocked("mixed@example.com") {
		t.Fatal("success under any casing must clear the lock")
	}
}
