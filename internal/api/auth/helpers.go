package auth

import (
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const user_login = "user_login"
const user_logout = "user_logout"
const user_register = "user_register"
const forgot_password = "forgot_password"
const reset_password = "reset_password"
const verify_email = "verify_email"
const resend_verification_email = "resend_verification_email"
const create_workspace = "create_workspace"
const update_workspace = "update_workspace"
const delete_workspace = "delete_workspace"
const transfer_workspace_ownership = "transfer_workspace_ownership"
const leave_workspace = "leave_workspace"
const send_workspace_invite = "send_workspace_invite"
const resend_workspace_invite = "resend_workspace_invite"
const reject_workspace_invite = "reject_workspace_invite"
const accept_workspace_invite = "accept_workspace_invite"
const revoke_workspace_invite = "revoke_workspace_invite"

// updateUserLocale syncs the stored language with the UI so emails go out in the recipient's language.
func updateUserLocale(r *http.Request, queries *repository.Queries, user *repository.User) {
	lang := i18n.LangFromContext(r.Context())
	if user.Locale == lang {
		return
	}
	if err := queries.UpdateUserLocale(r.Context(), repository.UpdateUserLocaleParams{
		ID:     user.ID,
		Locale: lang,
	}); err != nil {
		go jobs.LogErrorFor(user_login, user.Email, uuid.Nil, repository.UserObjectType, err)
		return
	}
	user.Locale = lang
	go addUserToCache(*user)
}

// bcrypt reads only 72 bytes; the validator counts characters, so multi-byte passwords need this byte check.
func passwordExceedsBcryptLimit(password string) bool {
	return len(password) > 72
}

const remove_user_from_workspace = "remove_user_from_workspace"

func toPartialUser(user repository.User) contracts.PartialUser {
	return contracts.PartialUserFromModel(user)
}

func cookieValue(r *http.Request, name string) string {
	if cookie, err := r.Cookie(name); err == nil {
		return cookie.Value
	}
	return ""
}

func setAuthCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Domain:   shared.Ternary(env.Env.IsProduction, env.Env.CookieDomain, "localhost"),
		MaxAge:   maxAge,
		Secure:   env.Env.IsProduction,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func removeAuthCookie(w http.ResponseWriter, name string) {
	setAuthCookie(w, name, "", -1)
}

func setTokenCookie(w http.ResponseWriter, token string) {
	setAuthCookie(w, "token", "Bearer "+token, 24*60*60)
}

func removeCookie(w http.ResponseWriter) {
	authn.ExpireTokenCookieHTTP(w)
}

// dummyPasswordHash equalizes timing of "no such account" and wrong-provider paths via bcrypt, preventing enumeration.
const dummyPasswordHash = "$2a$14$Ujd6QmqLoQVlkssjby1N..XWg6bMxtPXgOQjE8OI8R2ichQfYFuqy"

func comparePasswords(hashedPassword string, password string) bool {
	if err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password)); err != nil {
		fmt.Println(err)
		return false
	}
	return true
}

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	if err != nil {
		return "", err
	}

	return string(bytes), nil
}

func checkAccountPassword(r *http.Request, user repository.User, password string) error {
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return nil
	}
	// same lockout as login: a stolen session must not become an unthrottled password oracle through reauth.
	if authn.IsLoginLocked(user.Email) {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
	}
	if !comparePasswords(user.Password, password) {
		authn.RecordLoginFailure(user.Email)
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Password is incorrect"))
	}
	authn.RecordLoginSuccess(user.Email)
	return nil
}

// checkReauth proves control before sensitive changes: password for credentials, 2FA for OAuth with it enabled.
func checkReauth(r *http.Request, queries *repository.Queries, user repository.User, proof string) error {
	if user.Provider == repository.PROVIDER_CREDENTIALS {
		return checkAccountPassword(r, user, proof)
	}
	if user.TwoFactorEnabled {
		if authn.IsLoginLocked(user.Email) {
			return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
		}
		if !verifyTwoFactor(r.Context(), queries, user, proof) {
			authn.RecordLoginFailure(user.Email)
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid two-factor code"))
		}
		authn.RecordLoginSuccess(user.Email)
	}
	return nil
}
