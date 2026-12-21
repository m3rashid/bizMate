package auth

import (
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
)

func withTwoFactorEnv(t *testing.T) {
	t.Helper()
	harness.UseTestEnv(t, env.Environment{
		SessionSecret:          "0123456789abcdef0123456789abcdef",
		TwoFactorEncryptionKey: "abcdef0123456789abcdef0123456789",
	})
}

func testTOTP(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestTwoFactorChallengeOnlyMatchesTheCurrentAccount(t *testing.T) {
	user := repository.User{Email: "User@Example.com", TokenVersion: 3, EmailVerified: true}
	if !twoFactorChallengeMatches(user, "user@example.com", 3) {
		t.Fatal("a challenge for the current account should match")
	}
	if twoFactorChallengeMatches(user, "user@example.com", 2) {
		t.Fatal("a challenge from an older token version must not match")
	}
	if twoFactorChallengeMatches(user, "other@example.com", 3) {
		t.Fatal("a challenge for another email must not match")
	}
	unverified := user
	unverified.EmailVerified = false
	if twoFactorChallengeMatches(unverified, "user@example.com", 3) {
		t.Fatal("an unverified account must not complete a 2fa login")
	}
}

func TestTwoFactorChallengeSurvivesSessionSecretRotation(t *testing.T) {
	withTwoFactorEnv(t)

	user := repository.User{ID: uuid.Must(uuid.NewV7()), Email: "user@example.com", TokenVersion: 1, EmailVerified: true}
	challenge, err := generateTwoFactorChallenge(user)
	if err != nil {
		t.Fatal(err)
	}
	env.Env.SessionSecret = "rotated session secret that is long enough"

	userID, email, tokenVersion, err := parseTwoFactorChallenge(challenge)
	if err != nil {
		t.Fatalf("a pending challenge must survive SESSION_SECRET rotation: %v", err)
	}
	if userID != user.ID || email != user.Email || tokenVersion != user.TokenVersion {
		t.Fatalf("parsed challenge = %s %s %d", userID, email, tokenVersion)
	}
}
