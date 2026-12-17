package usertokens

import (
	"strings"
	"testing"
	"time"

	"bizMate/internal/platform/authn"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestEmailVerificationTokenRoundTrip(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")

	token, err := GenerateEmailVerification(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	claims, err := ParseEmailVerification(token)
	if err != nil {
		t.Fatalf("a freshly generated verification token must parse: %v", err)
	}
	if claims.UserID() != user.ID {
		t.Fatalf("subject = %s, want user id %s", claims.Subject, user.ID)
	}
	if claims.Purpose != emailVerificationPurpose {
		t.Fatalf("purpose = %q, want %q", claims.Purpose, emailVerificationPurpose)
	}
	if !claims.MatchesUser(user) {
		t.Fatal("a token must match the user whose current password hash produced it")
	}
}

func TestEmailVerificationTokenRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")

	expired, err := SignEmailVerification(user.ID, user.Email, user.Password, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEmailVerification(expired); err == nil {
		t.Fatal("an expired verification token must be rejected")
	}

	token, err := GenerateEmailVerification(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	// flip a char early in the signature: the last one only touches base64 padding bits and decodes identically.
	sigIndex := strings.LastIndex(token, ".") + 2
	replacement := "A"
	if token[sigIndex] == 'A' {
		replacement = "B"
	}
	tampered := token[:sigIndex] + replacement + token[sigIndex+1:]
	if _, err := ParseEmailVerification(tampered); err == nil {
		t.Fatal("a tampered verification token must be rejected")
	}

	sessionToken, err := authn.GenerateJWT(user.ID, user.Email, "", 0, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEmailVerification(sessionToken); err == nil {
		t.Fatal("a session JWT must not be usable as a verification token")
	}

	resetToken, err := GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEmailVerification(resetToken); err == nil {
		t.Fatal("a password reset token must not be usable as a verification token")
	}

	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{
		Purpose:     emailVerificationPurpose,
		Fingerprint: fingerprint(user.Email, user.Password),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   user.ID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEmailVerification(unsigned); err == nil {
		t.Fatal("a token with a non-HS256 algorithm must be rejected")
	}
}

func TestEmailVerificationTokenIsInvalidatedByAPasswordChange(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")

	token, err := GenerateEmailVerification(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseEmailVerification(token)
	if err != nil {
		t.Fatal(err)
	}

	changed := user
	changed.Password = "$2a$14$new-hash-after-reset"
	if claims.MatchesUser(changed) {
		t.Fatal("a verification token must die once the stored password hash changes")
	}

	changedEmail := user
	changedEmail.Email = "mallory@company.com"
	if claims.MatchesUser(changedEmail) {
		t.Fatal("a verification token must die once the stored email changes")
	}

	other := testUser(user.Password)
	if claims.MatchesUser(other) {
		t.Fatal("a verification token must not match a different user")
	}
}
