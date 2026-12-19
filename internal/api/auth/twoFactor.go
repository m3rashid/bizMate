package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/mailer"
	"bizMate/internal/platform/shared"

	oauthdomain "bizMate/internal/services/oauth"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	totpIssuer = "Bizmate"
	totpPeriod = 30
	totpDigits = 6
	// one step of clock skew on each side
	totpWindow = 1

	// secrets written before the dedicated key existed have no prefix
	twoFactorCipherPrefix = "v2:"
)

var base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)

var totpValidateOpts = totp.ValidateOpts{
	Period:    totpPeriod,
	Skew:      totpWindow,
	Digits:    otp.DigitsSix,
	Algorithm: otp.AlgorithmSHA1,
}

// deriveTwoFactorKey derives a per-purpose subkey so trusted-device tokens can't be mistaken for ciphertexts.
func deriveTwoFactorKey(purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(env.Env.TwoFactorEncryptionKey))
	mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

func twoFactorKey() []byte {
	return deriveTwoFactorKey("2fa-secret-encryption")
}

// twoFactorLegacyKey is the pre-migration key (sha256 of session secret); it only reads old secrets and challenges.
func twoFactorLegacyKey() []byte {
	sum := sha256.Sum256([]byte(env.Env.SessionSecret))
	return sum[:]
}

func twoFactorChallengeKey() []byte {
	return deriveTwoFactorKey("2fa-login-challenge")
}

func sealTwoFactorSecret(key []byte, secret string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(secret), nil)), nil
}

func openTwoFactorSecret(key []byte, encrypted string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("encrypted two-factor secret is too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func encryptTwoFactorSecret(secret string) (string, error) {
	sealed, err := sealTwoFactorSecret(twoFactorKey(), secret)
	if err != nil {
		return "", err
	}
	return twoFactorCipherPrefix + sealed, nil
}

func decryptTwoFactorSecret(encrypted string) (string, error) {
	if strings.HasPrefix(encrypted, twoFactorCipherPrefix) {
		return openTwoFactorSecret(twoFactorKey(), strings.TrimPrefix(encrypted, twoFactorCipherPrefix))
	}
	return openTwoFactorSecret(twoFactorLegacyKey(), encrypted)
}

func isLegacyTwoFactorSecret(encrypted string) bool {
	return !strings.HasPrefix(encrypted, twoFactorCipherPrefix)
}

// MigrateTwoFactorSecrets re-encrypts session-secret-bound secrets; idempotent and concurrent-safe via compare-and-set.
func MigrateTwoFactorSecrets() {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		log.Println("two-factor migration skipped, database unavailable:", err)
		return
	}
	queries := repository.New(pgConn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	users, err := queries.ListUsersWithTwoFactorSecret(ctx)
	if err != nil {
		log.Println("two-factor migration failed to list users:", err)
		return
	}
	migrated := 0
	for _, user := range users {
		if user.TwoFactorSecret == nil || !isLegacyTwoFactorSecret(*user.TwoFactorSecret) {
			continue
		}
		secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret)
		if err != nil {
			log.Printf("two-factor migration could not decrypt secret for user %s: %v", user.ID, err)
			continue
		}
		encrypted, err := encryptTwoFactorSecret(secret)
		if err != nil {
			log.Printf("two-factor migration could not encrypt secret for user %s: %v", user.ID, err)
			continue
		}
		rows, err := queries.UpdateUserTwoFactorSecretIfUnchanged(ctx, repository.UpdateUserTwoFactorSecretIfUnchangedParams{
			ID:        user.ID,
			NewSecret: &encrypted,
			OldSecret: user.TwoFactorSecret,
		})
		if err != nil {
			log.Printf("two-factor migration could not store secret for user %s: %v", user.ID, err)
			continue
		}
		migrated += int(rows)
	}
	if migrated > 0 {
		log.Printf("two-factor migration re-encrypted %d secret(s)", migrated)
	}
}

func generateTwoFactorSecret(accountName string) (secret string, uri string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: totpIssuer, AccountName: accountName})
	if err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

func verifyTOTP(secret, code string, at time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false
	}
	valid, err := totp.ValidateCustom(code, secret, at, totpValidateOpts)
	return err == nil && valid
}

func hashRecoveryCode(code string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	sum := sha256.Sum256([]byte(normalized))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// generateRecoveryCodes returns the plaintext codes once; only their hashes are stored.
func generateRecoveryCodes() ([]string, error) {
	codes := make([]string, 0, 8)
	for range 8 {
		raw := make([]byte, 5)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		encoded := strings.ToLower(base32NoPadding.EncodeToString(raw))
		codes = append(codes, encoded[:4]+"-"+encoded[4:])
	}
	return codes, nil
}

// verifyTwoFactor accepts a current TOTP code or an unused recovery code.
func verifyTwoFactor(ctx context.Context, queries *repository.Queries, user repository.User, code string) bool {
	if user.TwoFactorSecret != nil {
		if secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret); err == nil && verifyTOTP(secret, code, time.Now()) {
			return true
		}
	}

	rows, err := queries.ConsumeRecoveryCode(ctx, repository.ConsumeRecoveryCodeParams{
		UserID:   user.ID,
		CodeHash: hashRecoveryCode(code),
	})
	return err == nil && rows > 0
}

const twoFactorChallengePurpose = "2fa_login"

type twoFactorChallengeClaims struct {
	Purpose      string `json:"purpose"`
	UserID       string `json:"userId"`
	Email        string `json:"email"`
	TokenVersion int64  `json:"tokenVersion"`
	jwt.RegisteredClaims
}

func generateTwoFactorChallenge(user repository.User) (string, error) {
	claims := twoFactorChallengeClaims{
		Purpose:      twoFactorChallengePurpose,
		UserID:       user.ID.String(),
		Email:        user.Email,
		TokenVersion: user.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return authn.SignClaims(claims, twoFactorChallengeKey())
}

// twoFactorChallengeMatches rejects challenges minted before an email, password or verification change.
func twoFactorChallengeMatches(user repository.User, email string, tokenVersion int64) bool {
	return user.TokenVersion == tokenVersion && shared.NormalizeEmail(user.Email) == shared.NormalizeEmail(email) && user.EmailVerified
}

func parseTwoFactorChallenge(token string) (uuid.UUID, string, int64, error) {
	keys := [][]byte{twoFactorChallengeKey()}
	// challenges minted before the dedicated key are signed with the session secret; accept them until they expire.
	if legacy := twoFactorLegacyKey(); !hmac.Equal(legacy, keys[0]) {
		keys = append(keys, legacy)
	}

	for _, key := range keys {
		claims := &twoFactorChallengeClaims{}
		if err := authn.ParseClaims(token, key, claims); err != nil || claims.Purpose != twoFactorChallengePurpose {
			continue
		}
		userID, err := uuid.Parse(claims.UserID)
		if err != nil || userID == uuid.Nil {
			continue
		}
		return userID, claims.Email, claims.TokenVersion, nil
	}
	return uuid.Nil, "", 0, fmt.Errorf("invalid two-factor challenge")
}

func setupTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is already enabled"))
	}
	if err := checkAccountPassword(r, user, reqBody.Password); err != nil {
		return err
	}

	secret, uri, err := generateTwoFactorSecret(user.Email)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	encrypted, err := encryptTwoFactorSecret(secret)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.SetUserTwoFactorSecret(r.Context(), repository.SetUserTwoFactorSecretParams{
		ID:              userId,
		TwoFactorSecret: &encrypted,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(setup_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.TwoFactorSetup{Secret: secret, OtpauthUri: uri}, i18n.ToLocalStringCtx(r.Context(), "Scan or enter the secret in your authenticator app")))
	return nil
}

func enableTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorCodeReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is already enabled"))
	}
	if user.TwoFactorSecret == nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Start the two-factor setup first"))
	}

	secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret)
	if err != nil || !verifyTOTP(secret, reqBody.Code, time.Now()) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid two-factor code"))
	}

	codes, err := rotateRecoveryCodes(r.Context(), queries, userId, true)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	updated, err := queries.GetUserById(r.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)
	go sendTwoFactorStatusEmail(queries, user, true)
	go jobs.LogInfo(enable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.RecoveryCodes{RecoveryCodes: codes}, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication enabled")))
	return nil
}

func disableTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}
	if !user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is not enabled"))
	}

	if err := queries.DisableUserTwoFactor(r.Context(), userId); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.DeleteRecoveryCodes(r.Context(), userId); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	removeTrustedDeviceCookie(w)

	updated, err := queries.GetUserById(r.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)
	go sendTwoFactorStatusEmail(queries, user, false)
	go jobs.LogInfo(disable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication disabled")))
	return nil
}

// sendTwoFactorStatusEmail warns the owner on 2FA changes; a missing mailer must not break the change itself.
func sendTwoFactorStatusEmail(queries *repository.Queries, user repository.User, enabled bool) {
	if env.Env.MailerEmail == "" {
		return
	}
	if err := mailer.Enqueue(context.Background(), queries, mailer.EmailTwoFactorStatusToUser(user.Locale, user.Email, user.Name, enabled)); err != nil {
		jobs.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
}

// rotateRecoveryCodes atomically replaces recovery codes (2FA optional) so failure never leaves 2FA on with no codes.
func rotateRecoveryCodes(ctx context.Context, queries *repository.Queries, userId uuid.UUID, enable bool) ([]string, error) {
	codes, err := generateRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := queries.WithinTx(ctx, func(txQueries *repository.Queries) error {
		if err := txQueries.DeleteRecoveryCodes(ctx, userId); err != nil {
			return err
		}
		for _, code := range codes {
			if err := txQueries.CreateRecoveryCode(ctx, repository.CreateRecoveryCodeParams{
				UserID:   userId,
				CodeHash: hashRecoveryCode(code),
			}); err != nil {
				return err
			}
		}
		if enable {
			if err := txQueries.EnableUserTwoFactor(ctx, userId); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return codes, nil
}

func regenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if !user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is not enabled"))
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}

	codes, err := rotateRecoveryCodes(r.Context(), queries, userId, false)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(regenerate_recovery_codes, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.RecoveryCodes{RecoveryCodes: codes}, i18n.ToLocalStringCtx(r.Context(), "Recovery codes regenerated")))
	return nil
}
