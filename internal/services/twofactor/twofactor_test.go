package twofactor

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
)

// Test key base32("12345678901234567890") built at runtime so no credential-like literal is hardcoded; not a real secret.
var rfc6238Secret = base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))

func withTwoFactorEnv(t *testing.T) {
	t.Helper()
	harness.UseTestEnv(t, env.Environment{
		SessionSecret:          "0123456789abcdef0123456789abcdef",
		TwoFactorEncryptionKey: "abcdef0123456789abcdef0123456789",
	})
}

// RFC 6238 SHA-1 vectors, truncated to the 6 digits this app shows.
func TestTOTPMatchesRFC6238Vectors(t *testing.T) {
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
		if !VerifyTOTP(rfc6238Secret, vector.want, time.Unix(vector.unix, 0)) {
			t.Errorf("VerifyTOTP(%d) rejected the RFC code %s", vector.unix, vector.want)
		}
	}
}

func TestVerifyTOTPAcceptsOneStepOfClockSkew(t *testing.T) {
	now := time.Unix(1234567890, 0)
	code, err := totp.GenerateCode(rfc6238Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyTOTP(rfc6238Secret, code, now) {
		t.Fatal("current code must verify")
	}
	if !VerifyTOTP(rfc6238Secret, code, now.Add(Period*time.Second)) {
		t.Fatal("code from the previous step must verify")
	}
	if VerifyTOTP(rfc6238Secret, code, now.Add(3*Period*time.Second)) {
		t.Fatal("code older than the window must not verify")
	}
	if VerifyTOTP(rfc6238Secret, "000000", now) {
		t.Fatal("wrong code must not verify")
	}
}

func TestTwoFactorSecretIsEncryptedAtRest(t *testing.T) {
	withTwoFactorEnv(t)

	secret, uri, err := GenerateSecret("user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(uri, "otpauth://totp/") {
		t.Fatalf("setup URI = %q, want an otpauth URI", uri)
	}
	encrypted, err := Encrypt(secret)
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == secret {
		t.Fatal("secret must be stored as ciphertext, not plaintext")
	}
	decrypted, err := Decrypt(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != secret {
		t.Fatalf("decrypt(encrypt(secret)) = %q, want %q", decrypted, secret)
	}
}

func TestTwoFactorSecretSurvivesSessionSecretRotation(t *testing.T) {
	withTwoFactorEnv(t)

	encrypted, err := Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	env.Env.SessionSecret = "a completely different session secret value"
	decrypted, err := Decrypt(encrypted)
	if err != nil {
		t.Fatalf("rotating SESSION_SECRET must not break stored 2FA secrets: %v", err)
	}
	if decrypted != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("decrypted = %q", decrypted)
	}
}

func TestRecoveryCodeHashIgnoresCaseAndDashes(t *testing.T) {
	if HashRecoveryCode("AB12-CD34") != HashRecoveryCode("ab12cd34") {
		t.Fatal("recovery codes must hash the same regardless of case and dashes")
	}
	if HashRecoveryCode("ab12-cd34") == HashRecoveryCode("ab12-cd35") {
		t.Fatal("different recovery codes must not share a hash")
	}
}

func TestTrustedDeviceIsBoundToTheSecretAndTokenVersion(t *testing.T) {
	withTwoFactorEnv(t)

	secret := "JBSWY3DPEHPK3PXP"
	encrypted, err := Encrypt(secret)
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

	token, err := GenerateTrustedDeviceToken(user)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseTrustedDeviceToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if !TrustedDeviceMatches(claims, user) {
		t.Fatal("a fresh trusted-device token must match its account")
	}

	// a password/email change bumps the token version and must kill the device
	bumped := user
	bumped.TokenVersion = 4
	if TrustedDeviceMatches(claims, bumped) {
		t.Fatal("a token from an older token version must not match")
	}

	// re-enabling 2FA mints a new secret: old trusted devices must die
	otherSecret, err := Encrypt("OTHERSECRET234567")
	if err != nil {
		t.Fatal(err)
	}
	reenabled := user
	reenabled.TwoFactorSecret = &otherSecret
	if TrustedDeviceMatches(claims, reenabled) {
		t.Fatal("a token bound to another secret must not match")
	}

	disabled := user
	disabled.TwoFactorEnabled = false
	if TrustedDeviceMatches(claims, disabled) {
		t.Fatal("a trusted device must not bypass a disabled 2FA state")
	}
}

func TestTrustedDeviceTokenRejectsTampering(t *testing.T) {
	withTwoFactorEnv(t)

	encrypted, err := Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	user := repository.User{ID: uuid.Must(uuid.NewV7()), TwoFactorEnabled: true, TwoFactorSecret: &encrypted}
	token, err := GenerateTrustedDeviceToken(user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseTrustedDeviceToken(token + "x"); err == nil {
		t.Fatal("a tampered token must not parse")
	}
	if _, err := ParseTrustedDeviceToken(""); err == nil {
		t.Fatal("an empty token must not parse")
	}
}
