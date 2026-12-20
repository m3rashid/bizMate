package auth

import (
	"net/http"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/twofactor"
)

const trustedDeviceCookieName = "trusted_device"

// isTrustedDevice reports a valid, unexpired trust token for the account's current secret and token version.
func isTrustedDevice(r *http.Request, user repository.User) bool {
	token := cookieValue(r, trustedDeviceCookieName)
	if token == "" {
		return false
	}
	claims, err := twofactor.ParseTrustedDeviceToken(token)
	if err != nil {
		return false
	}
	return twofactor.TrustedDeviceMatches(claims, user)
}

func setTrustedDeviceCookie(w http.ResponseWriter, token string) {
	setAuthCookie(w, trustedDeviceCookieName, token, int(twofactor.TrustedDeviceDuration.Seconds()))
}

func removeTrustedDeviceCookie(w http.ResponseWriter) {
	removeAuthCookie(w, trustedDeviceCookieName)
}
