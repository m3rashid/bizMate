package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/mailer"
	"bizMate/internal/platform/shared"
	oauthdomain "bizMate/internal/services/oauth"
	"bizMate/internal/services/usertokens"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func passwordResetLink(token string) string {
	return env.Env.FrontendUrl + "/auth/reset-password?token=" + url.QueryEscape(token)
}

func forgotPassword(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.ForgotPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	email := shared.NormalizeEmail(reqBody.Email)
	genericMessage := i18n.ToLocalStringCtx(r.Context(), "If an account with that email exists, a password reset link has been sent")

	// same generic response while cooling down, checked before the lookup so the throttle cannot enumerate accounts.
	if !authn.AllowPasswordResetEmail(email) {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserByEmail(r.Context(), email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			go jobs.LogErrorFor(forgot_password, email, uuid.Nil, repository.UserObjectType, err)
			return httpx.NewError(http.StatusInternalServerError)
		}
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	if !canRecoverAccount(user) {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	token, err := usertokens.GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		go jobs.LogErrorFor(forgot_password, user.Email, uuid.Nil, repository.UserObjectType, err)
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	// best-effort: mail failures stay invisible to the caller so account existence cannot be inferred from the response
	go func() {
		if err := mailer.Enqueue(context.Background(), queries, mailer.EmailPasswordResetToUser(
			user.Locale,
			user.Email,
			user.Name,
			passwordResetLink(token),
		)); err != nil {
			jobs.LogErrorFor(forgot_password, user.Email, uuid.Nil, repository.UserObjectType, err)
		}
	}()

	go jobs.LogInfo(forgot_password, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
	return nil
}

func resetPassword(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.ResetPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if passwordExceedsBcryptLimit(reqBody.Password) {
		return httpx.NewError(
			http.StatusBadRequest,
			i18n.ToLocalStringCtx(r.Context(), "Password must be at most 72 characters"),
		)
	}

	claims, err := usertokens.ParsePasswordReset(reqBody.Token)
	if err != nil {
		return sendInvalidPasswordResetLink(w, r)
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), claims.UserID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sendInvalidPasswordResetLink(w, r)
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || !claims.MatchesUser(user) {
		return sendInvalidPasswordResetLink(w, r)
	}

	password, err := hashPassword(reqBody.Password)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	rows, err := queries.UpdateUserPassword(r.Context(), repository.UpdateUserPasswordParams{
		ID:          user.ID,
		Password:    password,
		OldPassword: user.Password,
	})
	if err != nil {
		go jobs.LogErrorFor(reset_password, user.Email, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}
	// another request used this link (or changed the password) between read and update: the hash no longer matched.
	if rows == 0 {
		return sendInvalidPasswordResetLink(w, r)
	}

	// the version bump already invalidates old tokens; revoke the rows too so the account page stops listing them as devices.
	if err := queries.RevokeAllUserSessions(r.Context(), user.ID); err != nil {
		go jobs.LogError(reset_password, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
	// a credential change also kills external agent connections: their OAuth tokens are not sessions and would keep working.
	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, user.ID)

	authn.RecordLoginSuccess(user.Email)
	go jobs.LogInfo(reset_password, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Password reset successfully")))
	return nil
}

// sendInvalidPasswordResetLink answers every bad-token case identically to hide expiry, reuse or deleted user.
func sendInvalidPasswordResetLink(w http.ResponseWriter, r *http.Request) error {
	httpx.SendJSON(w, http.StatusBadRequest, contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: i18n.ToLocalStringCtx(r.Context(), "Invalid or expired reset link"),
	})
	return nil
}

// canRecoverAccount requires verified credentials, so a mistyped signup address cannot hand the account to a stranger.
func canRecoverAccount(user repository.User) bool {
	return user.Provider == repository.PROVIDER_CREDENTIALS && user.EmailVerified
}
