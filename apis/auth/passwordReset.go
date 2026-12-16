package auth

import (
	"context"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func forgotPassword(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.ForgotPasswordReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	email := normalizeEmail(reqBody.Email)
	genericMessage := i18n.ToLocalStringCtx(r.Context(), "If an account with that email exists, a password reset link has been sent")

	// same generic response while cooling down, and checked before the lookup,
	// so the throttle cannot be used to enumerate accounts
	if !utils.AllowPasswordResetEmail(email) {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserByEmail(r.Context(), email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			go utils.LogError(
				forgot_password,
				email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"error": err.Error()},
			)
			return utils.NewError(http.StatusInternalServerError)
		}
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	if !canRecoverAccount(user) {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	token, err := generatePasswordResetToken(user.ID, user.Email, user.Password)
	if err != nil {
		go utils.LogError(
			forgot_password,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	// best-effort: mail failures stay invisible to the caller so account
	// existence cannot be inferred from the response
	go func() {
		pgConn, err := utils.GetPostgresDB()
		if err != nil {
			return
		}
		if err := mailer.Enqueue(context.Background(), repository.New(pgConn), mailer.EmailPasswordResetToUser(
			user.Locale,
			user.Email,
			user.Name,
			passwordResetLink(token),
		)); err != nil {
			utils.LogError(
				forgot_password,
				user.Email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"error": err.Error()},
			)
		}
	}()

	go utils.LogInfo(forgot_password, user.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
	return nil
}

func resetPassword(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.ResetPasswordReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if passwordExceedsBcryptLimit(reqBody.Password) {
		return utils.NewError(
			http.StatusBadRequest,
			i18n.ToLocalStringCtx(r.Context(), "Password must be at most 72 characters"),
		)
	}

	claims, err := parsePasswordResetToken(reqBody.Token)
	if err != nil {
		return sendInvalidPasswordResetLink(w, r)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), claims.userID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sendInvalidPasswordResetLink(w, r)
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || !claims.matchesUser(user) {
		return sendInvalidPasswordResetLink(w, r)
	}

	password, err := hashPassword(reqBody.Password)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	rows, err := queries.UpdateUserPassword(r.Context(), repository.UpdateUserPasswordParams{
		ID:          user.ID,
		Password:    password,
		OldPassword: user.Password,
	})
	if err != nil {
		go utils.LogError(
			reset_password,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	// another request already used this link (or the password changed) between
	// the read and the update: the hash no longer matched, so nothing was written
	if rows == 0 {
		return sendInvalidPasswordResetLink(w, r)
	}

	// the version bump already invalidates old tokens; revoke the rows too so
	// the account page does not keep listing them as active devices
	if err := queries.RevokeAllUserSessions(r.Context(), user.ID); err != nil {
		go utils.LogError(reset_password, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
	// a credential change also kills external agent connections, whose OAuth
	// tokens are not user sessions and would otherwise keep working
	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, user.ID)

	utils.RecordLoginSuccess(user.Email)
	go utils.LogInfo(reset_password, user.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Password reset successfully")))
	return nil
}

// sendInvalidPasswordResetLink answers every bad-token case identically, so a
// caller cannot distinguish expiry, reuse, a deleted user, or a Google account.
func sendInvalidPasswordResetLink(w http.ResponseWriter, r *http.Request) error {
	utils.SendJSON(w, http.StatusBadRequest, contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: i18n.ToLocalStringCtx(r.Context(), "Invalid or expired reset link"),
	})
	return nil
}

// canRecoverAccount reports whether a reset link may be sent: only a
// credentials account whose address was proven may recover, otherwise a
// mistyped signup address could hand the account to a stranger.
func canRecoverAccount(user repository.User) bool {
	return user.Provider == repository.PROVIDER_CREDENTIALS && user.EmailVerified
}
