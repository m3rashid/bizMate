// Package twofactor owns the two-factor primitives: secret sealing, TOTP verification and
// recovery-code hashing. HTTP handlers and session code consume it; it never touches requests.
package twofactor

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"bizMate/internal/platform/env"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	Issuer = "Bizmate"
	Period = 30
	Digits = 6
	// Window is one step of clock skew on each side.
	Window = 1
)

var (
	base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)
	validateOpts    = totp.ValidateOpts{
		Period:    Period,
		Skew:      Window,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	}
)

// DeriveKey derives a per-purpose subkey so trusted-device tokens can't be mistaken for ciphertexts.
func DeriveKey(purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(env.Env.TwoFactorEncryptionKey))
	mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

func SecretKey() []byte {
	return DeriveKey("2fa-secret-encryption")
}

func ChallengeKey() []byte {
	return DeriveKey("2fa-login-challenge")
}

func Seal(key []byte, secret string) (string, error) {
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

func Open(key []byte, encrypted string) (string, error) {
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

func Encrypt(secret string) (string, error) {
	return Seal(SecretKey(), secret)
}

func Decrypt(encrypted string) (string, error) {
	return Open(SecretKey(), encrypted)
}

func GenerateSecret(accountName string) (secret string, uri string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: Issuer, AccountName: accountName})
	if err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

func VerifyTOTP(secret, code string, at time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != Digits {
		return false
	}
	valid, err := totp.ValidateCustom(code, secret, at, validateOpts)
	return err == nil && valid
}

func HashRecoveryCode(code string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	sum := sha256.Sum256([]byte(normalized))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// GenerateRecoveryCodes returns the plaintext codes once; only their hashes are stored.
func GenerateRecoveryCodes() ([]string, error) {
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
