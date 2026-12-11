package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	totpIssuer = "Bizmate"
	totpPeriod = 30
	totpDigits = 6
	// one step of clock skew on each side
	totpWindow = 1
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func generateTwoFactorSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return totpEncoding.EncodeToString(raw), nil
}

func twoFactorKey() []byte {
	sum := sha256.Sum256([]byte(utils.Env.SessionSecret))
	return sum[:]
}

func encryptTwoFactorSecret(secret string) (string, error) {
	block, err := aes.NewCipher(twoFactorKey())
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

func decryptTwoFactorSecret(encrypted string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(twoFactorKey())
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

func totpCode(secret string, at time.Time) (string, error) {
	key, err := totpEncoding.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return "", err
	}

	counter := uint64(at.Unix()) / totpPeriod
	var counterBytes [8]byte
	binary.BigEndian.PutUint64(counterBytes[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(counterBytes[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])

	return fmt.Sprintf("%0*d", totpDigits, value%1_000_000), nil
}

func verifyTOTP(secret, code string, at time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false
	}
	for step := -totpWindow; step <= totpWindow; step++ {
		expected, err := totpCode(secret, at.Add(time.Duration(step)*totpPeriod*time.Second))
		if err != nil {
			return false
		}
		if hmac.Equal([]byte(expected), []byte(code)) {
			return true
		}
	}
	return false
}

func otpauthURI(email, secret string) string {
	return "otpauth://totp/" + url.PathEscape(totpIssuer+":"+email) +
		"?secret=" + secret +
		"&issuer=" + url.QueryEscape(totpIssuer) +
		fmt.Sprintf("&digits=%d&period=%d", totpDigits, totpPeriod)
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
		encoded := strings.ToLower(totpEncoding.EncodeToString(raw))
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
	return token.SignedString([]byte(utils.Env.SessionSecret))
}

// twoFactorChallengeMatches rejects a challenge issued before an email, password
// or verification change: the account's current state must still be the one the
// challenge was minted for.
func twoFactorChallengeMatches(user repository.User, email string, tokenVersion int64) bool {
	return user.TokenVersion == tokenVersion && normalizeEmail(user.Email) == normalizeEmail(email) && user.EmailVerified
}

func parseTwoFactorChallenge(token string) (uuid.UUID, string, int64, error) {
	claims := &twoFactorChallengeClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(token *jwt.Token) (interface{}, error) {
		return []byte(utils.Env.SessionSecret), nil
	})
	if err != nil || !parsed.Valid || claims.Purpose != twoFactorChallengePurpose {
		return uuid.Nil, "", 0, fmt.Errorf("invalid two-factor challenge")
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil || userID == uuid.Nil {
		return uuid.Nil, "", 0, fmt.Errorf("invalid two-factor challenge")
	}
	return userID, claims.Email, claims.TokenVersion, nil
}
