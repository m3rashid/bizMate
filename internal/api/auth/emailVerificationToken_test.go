package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func testEmailVerificationUser(passwordHash string) repository.User {
	return repository.User{
		ID:       uuid.New(),
		Email:    "alice@company.com",
		Password: passwordHash,
		Provider: repository.PROVIDER_CREDENTIALS,
	}
}

func TestEmailVerificationTokenRoundTrip(t *testing.T) {
	setPasswordResetTestEnv()
	user := testEmailVerificationUser("$2a$14$original-hash")

	token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	claims, err := parseEmailVerificationToken(token)
	if err != nil {
		t.Fatalf("a freshly generated verification token must parse: %v", err)
	}
	if claims.userID() != user.ID {
		t.Fatalf("subject = %s, want user id %s", claims.Subject, user.ID)
	}
	if claims.Purpose != emailVerificationTokenPurpose {
		t.Fatalf("purpose = %q, want %q", claims.Purpose, emailVerificationTokenPurpose)
	}
	if !claims.matchesUser(user) {
		t.Fatal("a token must match the user whose current password hash produced it")
	}
}

func TestEmailVerificationTokenRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	setPasswordResetTestEnv()
	user := testEmailVerificationUser("$2a$14$original-hash")

	expired, err := SignEmailVerificationToken(user.ID, user.Email, user.Password, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseEmailVerificationToken(expired); err == nil {
		t.Fatal("an expired verification token must be rejected")
	}

	token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password)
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
	if _, err := parseEmailVerificationToken(tampered); err == nil {
		t.Fatal("a tampered verification token must be rejected")
	}

	sessionToken, err := authn.GenerateJWT(user.ID, user.Email, "", 0, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseEmailVerificationToken(sessionToken); err == nil {
		t.Fatal("a session JWT must not be usable as a verification token")
	}

	resetToken, err := generatePasswordResetToken(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseEmailVerificationToken(resetToken); err == nil {
		t.Fatal("a password reset token must not be usable as a verification token")
	}

	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, userActionTokenClaims{
		Purpose:     emailVerificationTokenPurpose,
		Fingerprint: emailVerificationFingerprint(user.Email, user.Password),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    userActionTokenIssuer,
			Subject:   user.ID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseEmailVerificationToken(unsigned); err == nil {
		t.Fatal("a token with a non-HS256 algorithm must be rejected")
	}
}

func TestEmailVerificationTokenIsInvalidatedByAPasswordChange(t *testing.T) {
	setPasswordResetTestEnv()
	user := testEmailVerificationUser("$2a$14$original-hash")

	token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := parseEmailVerificationToken(token)
	if err != nil {
		t.Fatal(err)
	}

	changed := user
	changed.Password = "$2a$14$new-hash-after-reset"
	if claims.matchesUser(changed) {
		t.Fatal("a verification token must die once the stored password hash changes")
	}

	changedEmail := user
	changedEmail.Email = "mallory@company.com"
	if claims.matchesUser(changedEmail) {
		t.Fatal("a verification token must die once the stored email changes")
	}

	other := testEmailVerificationUser(user.Password)
	if claims.matchesUser(other) {
		t.Fatal("a verification token must not match a different user")
	}
}

func TestEmailVerificationLinkCarriesTheToken(t *testing.T) {
	setPasswordResetTestEnv()
	user := testEmailVerificationUser("$2a$14$original-hash")
	token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	link := emailVerificationLink(token)
	if !strings.HasPrefix(link, "http://localhost:3000/auth/verify-email?token=") || !strings.Contains(link, token) {
		t.Fatalf("verification link does not carry the signed token: %s", link)
	}
}

func TestVerifyEmailRejectsInvalidTokensWithoutLeakingData(t *testing.T) {
	setPasswordResetTestEnv()
	mux := http.NewServeMux()
	mux.Handle("POST /verify-email", httpx.Handler(verifyEmail))

	for _, token := range []string{"", "not-a-token"} {
		body := `{"token":"` + token + `"}`
		req := httptest.NewRequest(http.MethodPost, "/verify-email", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("invalid token %q: got %d, want 400", token, recorder.Code)
		}

		payload := struct {
			Success bool        `json:"success"`
			Message string      `json:"message"`
			Data    interface{} `json:"data"`
		}{}
		if err := json.NewDecoder(recorder.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Success || payload.Message != "Invalid or expired verification link" || payload.Data != nil {
			t.Fatalf("invalid token %q: unexpected response %+v", token, payload)
		}
	}
}
