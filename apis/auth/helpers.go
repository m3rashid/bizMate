package auth

import (
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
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

// updateUserLocale keeps the stored language in sync with the UI so emails are
// sent in the recipient's language.
func updateUserLocale(r *http.Request, queries *repository.Queries, user *repository.User) {
	lang := i18n.LangFromContext(r.Context())
	if user.Locale == lang {
		return
	}
	if err := queries.UpdateUserLocale(r.Context(), repository.UpdateUserLocaleParams{
		ID:     user.ID,
		Locale: lang,
	}); err != nil {
		go utils.LogError(
			user_login,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return
	}
	user.Locale = lang
	go addUserToCache(*user)
}

// normalizeEmail folds emails to their case-insensitive form (RFC 5321).
// Mixed-case squatting (registering BOB@x against bob@x) used to defeat the
// unique constraint and hijack workspace invites.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// bcrypt only reads the first 72 bytes and errors beyond them. The validator's
// max tag counts characters, so multi-byte passwords need this byte check too.
func passwordExceedsBcryptLimit(password string) bool {
	return len(password) > 72
}

// isUniqueViolation reports a Postgres unique constraint violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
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
		Domain:   utils.Ternary(*utils.Env.IsProduction, utils.Env.CookieDomain, "localhost"),
		MaxAge:   maxAge,
		Secure:   *utils.Env.IsProduction,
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
	utils.ExpireTokenCookieHTTP(w)
}

// dummyPasswordHash equalizes the timing of the "no such account" and wrong
// provider paths with a real bcrypt comparison, so login cannot be used to
// enumerate accounts.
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
