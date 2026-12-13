package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"time"

	"bizMate/repository"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

const (
	trustedDeviceCookieName = "trusted_device"
	trustedDevicePurpose    = "2fa_trusted_device"
	trustedDeviceDuration   = 30 * 24 * time.Hour
)

type trustedDeviceClaims struct {
	Purpose string `json:"purpose"`
	UserID  string `json:"userId"`
	// the secret the device was trusted against: re-enabling 2FA mints a new
	// secret and so invalidates every old trusted device
	TwoFactorBinding string `json:"twoFactorBinding"`
	TokenVersion     int64  `json:"tokenVersion"`
	jwt.RegisteredClaims
}

func twoFactorTrustedDeviceKey() []byte {
	return deriveTwoFactorKey("2fa-trusted-device")
}

// twoFactorBinding fingerprints the decrypted secret without exposing it. It
// stays stable across the encryption-key migration because it hashes plaintext.
func twoFactorBinding(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func generateTrustedDeviceToken(user repository.User) (string, error) {
	if user.TwoFactorSecret == nil {
		return "", fiber.ErrBadRequest
	}
	secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret)
	if err != nil {
		return "", err
	}
	claims := trustedDeviceClaims{
		Purpose:          trustedDevicePurpose,
		UserID:           user.ID.String(),
		TwoFactorBinding: twoFactorBinding(secret),
		TokenVersion:     user.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(trustedDeviceDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(twoFactorTrustedDeviceKey())
}

func parseTrustedDeviceToken(token string) (*trustedDeviceClaims, error) {
	claims := &trustedDeviceClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fiber.ErrUnauthorized
		}
		return twoFactorTrustedDeviceKey(), nil
	})
	if err != nil || !parsed.Valid || claims.Purpose != trustedDevicePurpose {
		return nil, fiber.ErrUnauthorized
	}
	return claims, nil
}

func trustedDeviceMatches(claims *trustedDeviceClaims, user repository.User) bool {
	if !user.TwoFactorEnabled || user.TwoFactorSecret == nil {
		return false
	}
	if claims.UserID != user.ID.String() || claims.TokenVersion != user.TokenVersion {
		return false
	}
	secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(claims.TwoFactorBinding), []byte(twoFactorBinding(secret))) == 1
}

// isTrustedDevice reports whether this browser holds a valid, unexpired
// trust token for the account's current secret and token version.
func isTrustedDevice(ctx *fiber.Ctx, user repository.User) bool {
	token := ctx.Cookies(trustedDeviceCookieName)
	if token == "" {
		return false
	}
	claims, err := parseTrustedDeviceToken(token)
	if err != nil {
		return false
	}
	return trustedDeviceMatches(claims, user)
}

func setTrustedDeviceCookie(ctx *fiber.Ctx, token string) {
	setAuthCookie(ctx, trustedDeviceCookieName, token, int(trustedDeviceDuration.Seconds()))
}

func removeTrustedDeviceCookie(ctx *fiber.Ctx) {
	removeAuthCookie(ctx, trustedDeviceCookieName)
}
