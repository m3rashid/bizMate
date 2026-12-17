package usertokens

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/services/invites"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func setTestEnv() {
	// keep values the harness already set: overwriting the session secret would invalidate every token minted before this.
	if env.Env.SessionSecret == "" {
		env.Env.SessionSecret = "0123456789abcdef0123456789abcdef"
	}
}

func testUser(passwordHash string) repository.User {
	return repository.User{
		ID:       uuid.New(),
		Email:    "alice@company.com",
		Password: passwordHash,
		Provider: repository.PROVIDER_CREDENTIALS,
	}
}

func TestPasswordResetTokenRoundTrip(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")

	token, err := GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	claims, err := ParsePasswordReset(token)
	if err != nil {
		t.Fatalf("a freshly generated reset token must parse: %v", err)
	}
	if claims.UserID() != user.ID {
		t.Fatalf("subject = %s, want user id %s", claims.Subject, user.ID)
	}
	if claims.Purpose != passwordResetPurpose {
		t.Fatalf("purpose = %q, want %q", claims.Purpose, passwordResetPurpose)
	}
	if !claims.MatchesUser(user) {
		t.Fatal("a token must match the user whose current password hash produced it")
	}
}

func TestPasswordResetTokenRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")

	expired, err := SignPasswordReset(user.ID, user.Email, user.Password, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePasswordReset(expired); err == nil {
		t.Fatal("an expired reset token must be rejected")
	}

	token, err := GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	// flip a byte of the decoded signature: the last base64 char can leave the decoded bytes identical (unused bits).
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token shape: %q", token)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	signature[0] ^= 0xff
	tampered := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(signature)
	if tampered == token {
		t.Fatal("test bug: tampering must change the token")
	}
	if _, err := ParsePasswordReset(tampered); err == nil {
		t.Fatal("a tampered reset token must be rejected")
	}

	sessionToken, err := authn.GenerateJWT(user.ID, user.Email, "", 0, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePasswordReset(sessionToken); err == nil {
		t.Fatal("a session JWT must not be usable as a reset token")
	}

	wrongPurpose, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		Purpose:     invites.TokenPurpose,
		Fingerprint: fingerprint(user.Email, user.Password),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(env.Env.SessionSecret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePasswordReset(wrongPurpose); err == nil {
		t.Fatal("a token with another purpose must be rejected")
	}

	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{
		Purpose:     passwordResetPurpose,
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
	if _, err := ParsePasswordReset(unsigned); err == nil {
		t.Fatal("a token with a non-HS256 algorithm must be rejected")
	}

	env.Env.SessionSecret = "ffffffffffffffffffffffffffffffff"
	if _, err := ParsePasswordReset(token); err == nil {
		t.Fatal("a token signed with another secret must be rejected")
	}
}

func TestPasswordResetTokenIsInvalidatedByAPasswordChange(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")

	token, err := GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParsePasswordReset(token)
	if err != nil {
		t.Fatal(err)
	}
	if !claims.MatchesUser(user) {
		t.Fatal("the token must match the password hash it was generated from")
	}

	changed := user
	changed.Password = "$2a$14$new-hash-after-reset"
	if claims.MatchesUser(changed) {
		t.Fatal("a reset token must die once the stored password hash changes")
	}

	changedEmail := user
	changedEmail.Email = "mallory@company.com"
	if claims.MatchesUser(changedEmail) {
		t.Fatal("a reset token must die once the stored email changes")
	}

	other := testUser(user.Password)
	if claims.MatchesUser(other) {
		t.Fatal("a reset token must not match a different user")
	}
}

func TestPasswordResetTokenIsNotAcceptedAsASession(t *testing.T) {
	setTestEnv()
	user := testUser("$2a$14$original-hash")
	token, err := GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	app := http.NewServeMux()
	httpx.Route(app, "GET /protected", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		httpx.SendStatus(w, http.StatusOK)
		return nil
	}), authn.CheckAuthWithoutWorkspace)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("reset token as a session: got %d, want 401", recorder.Code)
	}
}
