package auth

import (
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func TestTrustedDeviceIsBoundToTheSecretAndTokenVersion(t *testing.T) {
	withTwoFactorEnv(t)

	secret := "JBSWY3DPEHPK3PXP"
	encrypted, err := encryptTwoFactorSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	user := repository.User{
		ID:               uuid.Must(uuid.NewV7()),
		Email:            "user@example.com",
		TokenVersion:     3,
		TwoFactorEnabled: true,
		TwoFactorSecret:  &encrypted,
	}

	token, err := generateTrustedDeviceToken(user)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := parseTrustedDeviceToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if !trustedDeviceMatches(claims, user) {
		t.Fatal("a fresh trusted-device token must match its account")
	}

	// a password/email change bumps the token version and must kill the device
	bumped := user
	bumped.TokenVersion = 4
	if trustedDeviceMatches(claims, bumped) {
		t.Fatal("a token from an older token version must not match")
	}

	// re-enabling 2FA mints a new secret: old trusted devices must die
	otherSecret, err := encryptTwoFactorSecret("OTHERSECRET234567")
	if err != nil {
		t.Fatal(err)
	}
	reenabled := user
	reenabled.TwoFactorSecret = &otherSecret
	if trustedDeviceMatches(claims, reenabled) {
		t.Fatal("a token bound to another secret must not match")
	}

	disabled := user
	disabled.TwoFactorEnabled = false
	if trustedDeviceMatches(claims, disabled) {
		t.Fatal("a trusted device must not bypass a disabled 2FA state")
	}
}

func TestTrustedDeviceTokenRejectsTampering(t *testing.T) {
	withTwoFactorEnv(t)

	encrypted, err := encryptTwoFactorSecret("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	user := repository.User{ID: uuid.Must(uuid.NewV7()), TwoFactorEnabled: true, TwoFactorSecret: &encrypted}
	token, err := generateTrustedDeviceToken(user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseTrustedDeviceToken(token + "x"); err == nil {
		t.Fatal("a tampered token must not parse")
	}
	if _, err := parseTrustedDeviceToken(""); err == nil {
		t.Fatal("an empty token must not parse")
	}
}
