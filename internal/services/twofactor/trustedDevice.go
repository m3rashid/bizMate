package twofactor

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"

	"github.com/golang-jwt/jwt/v5"
)

const (
	TrustedDeviceDuration = 30 * 24 * time.Hour
	trustedDevicePurpose  = "2fa_trusted_device"
)

var (
	ErrTrustedDeviceUnauthorized = errors.New("invalid trusted device token")
	ErrTwoFactorNotConfigured    = errors.New("two-factor is not configured")
)

type TrustedDeviceClaims struct {
	Purpose string `json:"purpose"`
	UserID  string `json:"userId"`
	// TwoFactorBinding is the secret the device was trusted against: re-enabling 2FA mints a new secret and invalidates every old device.
	TwoFactorBinding string `json:"twoFactorBinding"`
	TokenVersion     int64  `json:"tokenVersion"`
	jwt.RegisteredClaims
}

func trustedDeviceKey() []byte {
	return DeriveKey("2fa-trusted-device")
}

// binding fingerprints the decrypted secret without exposing it; plaintext hashing survives key migration.
func binding(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func GenerateTrustedDeviceToken(user repository.User) (string, error) {
	if user.TwoFactorSecret == nil {
		return "", ErrTwoFactorNotConfigured
	}
	secret, err := Decrypt(*user.TwoFactorSecret)
	if err != nil {
		return "", err
	}
	claims := TrustedDeviceClaims{
		Purpose:          trustedDevicePurpose,
		UserID:           user.ID.String(),
		TwoFactorBinding: binding(secret),
		TokenVersion:     user.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TrustedDeviceDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return authn.SignClaims(claims, trustedDeviceKey())
}

func ParseTrustedDeviceToken(token string) (*TrustedDeviceClaims, error) {
	claims := &TrustedDeviceClaims{}
	if err := authn.ParseClaims(token, trustedDeviceKey(), claims); err != nil || claims.Purpose != trustedDevicePurpose {
		return nil, ErrTrustedDeviceUnauthorized
	}
	return claims, nil
}

func TrustedDeviceMatches(claims *TrustedDeviceClaims, user repository.User) bool {
	if !user.TwoFactorEnabled || user.TwoFactorSecret == nil {
		return false
	}
	if claims.UserID != user.ID.String() || claims.TokenVersion != user.TokenVersion {
		return false
	}
	secret, err := Decrypt(*user.TwoFactorSecret)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(claims.TwoFactorBinding), []byte(binding(secret))) == 1
}
