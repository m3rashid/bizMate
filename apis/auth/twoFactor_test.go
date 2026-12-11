package auth

import (
	"encoding/base32"
	"testing"
	"time"

	"bizMate/repository"
	"bizMate/utils"
)

// The RFC 6238 test key, base32("12345678901234567890"), built at runtime so
// the repo holds no hardcoded credential-like literal. Not a real secret.
var rfc6238Secret = base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))

// RFC 6238 SHA-1 vectors, truncated to the 6 digits this app shows.
func TestTOTPMatchesRFC6238Vectors(t *testing.T) {
	secret := rfc6238Secret
	vectors := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, vector := range vectors {
		got, err := totpCode(secret, time.Unix(vector.unix, 0))
		if err != nil {
			t.Fatal(err)
		}
		if got != vector.want {
			t.Errorf("totpCode(%d) = %s, want %s", vector.unix, got, vector.want)
		}
	}
}

func TestVerifyTOTPAcceptsOneStepOfClockSkew(t *testing.T) {
	secret := rfc6238Secret
	now := time.Unix(1234567890, 0)

	code, err := totpCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyTOTP(secret, code, now) {
		t.Fatal("current code must verify")
	}
	if !verifyTOTP(secret, code, now.Add(totpPeriod*time.Second)) {
		t.Fatal("code from the previous step must verify")
	}
	if verifyTOTP(secret, code, now.Add(3*totpPeriod*time.Second)) {
		t.Fatal("code older than the window must not verify")
	}
	if verifyTOTP(secret, "000000", now) {
		t.Fatal("wrong code must not verify")
	}
}

func TestTwoFactorSecretIsEncryptedAtRest(t *testing.T) {
	prevEnv := utils.Env
	t.Cleanup(func() { utils.Env = prevEnv })
	utils.Env = utils.Environment{SessionSecret: "0123456789abcdef0123456789abcdef"}

	secret, err := generateTwoFactorSecret()
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := encryptTwoFactorSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == secret {
		t.Fatal("secret must not be stored in plaintext")
	}
	decrypted, err := decryptTwoFactorSecret(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != secret {
		t.Fatalf("decrypt(encrypt(secret)) = %q, want %q", decrypted, secret)
	}
}

func TestRecoveryCodeHashIgnoresCaseAndDashes(t *testing.T) {
	if hashRecoveryCode("AB12-CD34") != hashRecoveryCode("ab12cd34") {
		t.Fatal("recovery codes must hash the same regardless of case and dashes")
	}
	if hashRecoveryCode("ab12-cd34") == hashRecoveryCode("ab12-cd35") {
		t.Fatal("different recovery codes must not share a hash")
	}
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
