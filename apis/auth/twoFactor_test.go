package auth

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
)

// The RFC 6238 test key, base32("12345678901234567890"), built at runtime so
// the repo holds no hardcoded credential-like literal. Not a real secret.
var rfc6238Secret = base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))

func withTwoFactorEnv(t *testing.T) {
	t.Helper()
	prev := utils.Env
	t.Cleanup(func() { utils.Env = prev })
	utils.Env = utils.Environment{
		SessionSecret:          "0123456789abcdef0123456789abcdef",
		TwoFactorEncryptionKey: "abcdef0123456789abcdef0123456789",
	}
}

func testTOTP(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return code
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
		if !verifyTOTP(rfc6238Secret, vector.want, time.Unix(vector.unix, 0)) {
			t.Errorf("verifyTOTP(%d) rejected the RFC code %s", vector.unix, vector.want)
		}
	}
}

func TestVerifyTOTPAcceptsOneStepOfClockSkew(t *testing.T) {
	now := time.Unix(1234567890, 0)
	code, err := totp.GenerateCode(rfc6238Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyTOTP(rfc6238Secret, code, now) {
		t.Fatal("current code must verify")
	}
	if !verifyTOTP(rfc6238Secret, code, now.Add(totpPeriod*time.Second)) {
		t.Fatal("code from the previous step must verify")
	}
	if verifyTOTP(rfc6238Secret, code, now.Add(3*totpPeriod*time.Second)) {
		t.Fatal("code older than the window must not verify")
	}
	if verifyTOTP(rfc6238Secret, "000000", now) {
		t.Fatal("wrong code must not verify")
	}
}

func TestTwoFactorSecretIsEncryptedAtRest(t *testing.T) {
	withTwoFactorEnv(t)

	secret, uri, err := generateTwoFactorSecret("user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(uri, "otpauth://totp/") {
		t.Fatalf("setup URI = %q, want an otpauth URI", uri)
	}
	encrypted, err := encryptTwoFactorSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == secret || !strings.HasPrefix(encrypted, twoFactorCipherPrefix) {
		t.Fatal("secret must be stored in versioned ciphertext, not plaintext")
	}
	decrypted, err := decryptTwoFactorSecret(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != secret {
		t.Fatalf("decrypt(encrypt(secret)) = %q, want %q", decrypted, secret)
	}
}

func TestTwoFactorSecretSurvivesSessionSecretRotation(t *testing.T) {
	withTwoFactorEnv(t)

	encrypted, err := encryptTwoFactorSecret("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	utils.Env.SessionSecret = "a completely different session secret value"
	decrypted, err := decryptTwoFactorSecret(encrypted)
	if err != nil {
		t.Fatalf("rotating SESSION_SECRET must not break stored 2FA secrets: %v", err)
	}
	if decrypted != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("decrypted = %q", decrypted)
	}
}

func TestLegacyTwoFactorSecretStillDecryptsAndMigrates(t *testing.T) {
	withTwoFactorEnv(t)

	legacy, err := sealTwoFactorSecret(twoFactorLegacyKey(), "LEGACYSECRET234567")
	if err != nil {
		t.Fatal(err)
	}
	if !isLegacyTwoFactorSecret(legacy) {
		t.Fatal("an unprefixed ciphertext is the legacy format")
	}
	secret, err := decryptTwoFactorSecret(legacy)
	if err != nil {
		t.Fatalf("legacy secret must decrypt: %v", err)
	}
	migrated, err := encryptTwoFactorSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	if isLegacyTwoFactorSecret(migrated) {
		t.Fatal("re-encrypted secrets must use the dedicated key")
	}
	if decrypted, err := decryptTwoFactorSecret(migrated); err != nil || decrypted != secret {
		t.Fatalf("migrated secret = %q (%v)", decrypted, err)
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

func TestTwoFactorChallengeSurvivesSessionSecretRotation(t *testing.T) {
	withTwoFactorEnv(t)

	user := repository.User{ID: uuid.Must(uuid.NewV7()), Email: "user@example.com", TokenVersion: 1, EmailVerified: true}
	challenge, err := generateTwoFactorChallenge(user)
	if err != nil {
		t.Fatal(err)
	}
	utils.Env.SessionSecret = "rotated session secret that is long enough"

	userID, email, tokenVersion, err := parseTwoFactorChallenge(challenge)
	if err != nil {
		t.Fatalf("a pending challenge must survive SESSION_SECRET rotation: %v", err)
	}
	if userID != user.ID || email != user.Email || tokenVersion != user.TokenVersion {
		t.Fatalf("parsed challenge = %s %s %d", userID, email, tokenVersion)
	}
}

func TestLegacyTwoFactorChallengeStillParses(t *testing.T) {
	withTwoFactorEnv(t)

	userID := uuid.Must(uuid.NewV7())
	claims := twoFactorChallengeClaims{
		Purpose:      twoFactorChallengePurpose,
		UserID:       userID.String(),
		Email:        "user@example.com",
		TokenVersion: 2,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}
	legacy, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(twoFactorLegacyKey())
	if err != nil {
		t.Fatal(err)
	}
	parsedID, _, _, err := parseTwoFactorChallenge(legacy)
	if err != nil || parsedID != userID {
		t.Fatalf("in-flight legacy challenge = %s (%v)", parsedID, err)
	}
}
