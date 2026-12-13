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
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/utils"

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

// deriveTwoFactorKey gives every use of the master 2FA key its own subkey, so
// a trusted-device token can never be mistaken for a ciphertext or challenge.
func deriveTwoFactorKey(purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(utils.Env.TwoFactorEncryptionKey))
	mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

func twoFactorKey() []byte {
	return deriveTwoFactorKey("2fa-secret-encryption")
}

// twoFactorLegacyKey is the pre-migration key: sha256 of the session signing
// secret. It only exists to read old secrets, challenges and nothing else.
func twoFactorLegacyKey() []byte {
	sum := sha256.Sum256([]byte(utils.Env.SessionSecret))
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

// MigrateTwoFactorSecrets re-encrypts every secret still bound to the session
// signing secret. It is idempotent and safe to run on every boot and from
// several instances at once: the update only applies while the stored value is
// still the one that was read.
func MigrateTwoFactorSecrets() {
	pgConn, err := utils.GetPostgresDB()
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
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(twoFactorChallengeKey())
}

// twoFactorChallengeMatches rejects a challenge issued before an email, password
// or verification change: the account's current state must still be the one the
// challenge was minted for.
func twoFactorChallengeMatches(user repository.User, email string, tokenVersion int64) bool {
	return user.TokenVersion == tokenVersion && normalizeEmail(user.Email) == normalizeEmail(email) && user.EmailVerified
}

func parseTwoFactorChallenge(token string) (uuid.UUID, string, int64, error) {
	keys := [][]byte{twoFactorChallengeKey()}
	// challenges minted before the dedicated key existed are signed with the
	// session secret; accept them until they expire (five minutes)
	if legacy := twoFactorLegacyKey(); !hmac.Equal(legacy, keys[0]) {
		keys = append(keys, legacy)
	}

	for _, key := range keys {
		claims := &twoFactorChallengeClaims{}
		parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
			if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return key, nil
		})
		if err != nil || !parsed.Valid || claims.Purpose != twoFactorChallengePurpose {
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
