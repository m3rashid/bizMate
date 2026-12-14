package auth

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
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
const reject_workspace_invite = "reject_workspace_invite"
const accept_workspace_invite = "accept_workspace_invite"
const revoke_workspace_invite = "revoke_workspace_invite"

// updateUserLocale keeps the stored language in sync with the UI so emails are
// sent in the recipient's language.
func updateUserLocale(ctx *fiber.Ctx, queries *repository.Queries, user *repository.User) {
	lang := i18n.LangFromCtx(ctx)
	if user.Locale == lang {
		return
	}
	if err := queries.UpdateUserLocale(ctx.Context(), repository.UpdateUserLocaleParams{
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

type redisterBodyReq struct {
	Name     string `json:"name" validate:"required,min=3,max=50"`
	Email    string `json:"email" validate:"required,email,min=5,max=254"`
	Phone    string `json:"phone,omitempty"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

type loginBodyReq struct {
	Email    string `json:"email" validate:"required,email,min=3,max=254"`
	Password string `json:"password" validate:"required"`
}

type forgotPasswordReq struct {
	Email string `json:"email" validate:"required,email,min=5,max=254"`
}

type resetPasswordReq struct {
	Token    string `json:"token"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

type verifyEmailReq struct {
	Token string `json:"token"`
}

type resendVerificationReq struct {
	Email string `json:"email" validate:"required,email,min=5,max=254"`
}

type createWorkspaceReq struct {
	Name        string `json:"name" validate:"required,min=3,max=50"`
	Color       string `json:"color" validate:"required"`
	Description string `json:"description" validate:"max=500"`
}

type acceptOrRejectWorkspaceInviteReq struct {
	InviteID uuid.UUID `json:"inviteId" validate:"required"`
	Accepted *bool     `json:"accepted" validate:"required"`
	// only required when accepting: it proves ownership of the invited email
	Token string `json:"token"`
}

type sendWorkspaceInviteReq struct {
	Email string `json:"email" validate:"required,email"`
}

type revokeWorkspaceInviteReq struct {
	InviteID uuid.UUID `json:"inviteId" validate:"required"`
}

type removeUserFromWorkspaceReqBody struct {
	UserID uuid.UUID `json:"userId" validate:"required"`
}

type partialUser struct {
	ID        uuid.UUID          `json:"id"`
	Name      string             `json:"name"`
	Email     string             `json:"email"`
	Avatar    string             `json:"avatar"`
	CreatedAt pgtype.Timestamptz `json:"createdAt"`
}

func toPartialUser(user repository.User) partialUser {
	return partialUser{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		Avatar:    user.Avatar,
		CreatedAt: user.CreatedAt,
	}
}

func setAuthCookie(ctx *fiber.Ctx, name, value string, maxAge int) {
	ctx.Cookie(&fiber.Cookie{
		HTTPOnly: true,
		Name:     name,
		Value:    value,
		Secure:   *utils.Env.IsProduction,
		Domain:   utils.Ternary(*utils.Env.IsProduction, utils.Env.CookieDomain, "localhost"),
		Path:     "/",
		SameSite: "Lax",
		MaxAge:   maxAge,
	})
}

func removeAuthCookie(ctx *fiber.Ctx, name string) {
	setAuthCookie(ctx, name, "", -1)
}

func setTokenCookie(ctx *fiber.Ctx, token string) {
	setAuthCookie(ctx, "token", "Bearer "+token, 24*60*60)
}

func removeCookie(ctx *fiber.Ctx) {
	utils.ExpireTokenCookie(ctx)
}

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

type updateWorkspaceReq struct {
	Name        string `json:"name" validate:"required,min=3,max=50"`
	Color       string `json:"color" validate:"required"`
	Description string `json:"description" validate:"max=500"`
}

type transferWorkspaceOwnershipReq struct {
	UserID uuid.UUID `json:"userId" validate:"required"`
}

type deleteWorkspaceReq struct {
	Password string `json:"password"`
}
