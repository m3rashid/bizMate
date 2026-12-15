package auth

import (
	"context"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func verifyEmail(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.VerifyEmailReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	claims, err := parseEmailVerificationToken(reqBody.Token)
	if err != nil {
		return sendInvalidEmailVerificationLink(w, r)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), claims.userID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sendInvalidEmailVerificationLink(w, r)
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || user.EmailVerified || !claims.matchesUser(user) {
		return sendInvalidEmailVerificationLink(w, r)
	}

	// conditional update: two concurrent clicks can only verify once
	rows, err := queries.MarkUserEmailVerified(r.Context(), user.ID)
	if err != nil {
		go utils.LogError(
			verify_email,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return sendInvalidEmailVerificationLink(w, r)
	}

	user.EmailVerified = true
	go addUserToCache(user)
	go utils.LogInfo(verify_email, user.Email, user.ID, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Email verified successfully")))
	return nil
}

func resendVerificationEmail(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.ResendVerificationReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	email := normalizeEmail(reqBody.Email)
	genericMessage := i18n.ToLocalStringCtx(r.Context(), "If an account with that email exists, a verification link has been sent")

	// same generic response while cooling down, and checked before the lookup,
	// so the throttle cannot be used to enumerate accounts
	if !utils.AllowVerificationEmail(email) {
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
				resend_verification_email,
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

	if user.Provider != repository.PROVIDER_CREDENTIALS || user.EmailVerified {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password)
	if err != nil {
		go utils.LogError(
			resend_verification_email,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	sendEmailVerification(user, token, resend_verification_email)
	go utils.LogInfo(resend_verification_email, user.Email, user.ID, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
	return nil
}

// sendEmailVerification is best-effort: mail failures are logged and never
// change the response, so they cannot reveal whether the account exists.
func sendEmailVerification(user repository.User, token string, event string) {
	go func() {
		pgConn, err := utils.GetPostgresDB()
		if err != nil {
			return
		}
		if err := mailer.Enqueue(context.Background(), repository.New(pgConn), mailer.EmailVerifyEmailToUser(
			user.Locale,
			user.Email,
			user.Name,
			emailVerificationLink(token),
		)); err != nil {
			utils.LogError(
				event,
				user.Email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"error": err.Error()},
			)
		}
	}()
}

// sendInvalidEmailVerificationLink answers every bad-token case identically, so
// a caller cannot distinguish expiry, reuse, a deleted user, or a Google account.
func sendInvalidEmailVerificationLink(w http.ResponseWriter, r *http.Request) error {
	utils.SendJSON(w, http.StatusBadRequest, contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: i18n.ToLocalStringCtx(r.Context(), "Invalid or expired verification link"),
	})
	return nil
}
