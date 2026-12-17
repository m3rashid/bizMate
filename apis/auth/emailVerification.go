package auth

import (
	"context"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func verifyEmail(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.VerifyEmailReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	claims, err := parseEmailVerificationToken(reqBody.Token)
	if err != nil {
		return sendInvalidEmailVerificationLink(w, r)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), claims.userID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sendInvalidEmailVerificationLink(w, r)
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || user.EmailVerified || !claims.matchesUser(user) {
		return sendInvalidEmailVerificationLink(w, r)
	}

	// conditional update: two concurrent clicks can only verify once
	rows, err := queries.MarkUserEmailVerified(r.Context(), user.ID)
	if err != nil {
		go jobs.LogErrorFor(verify_email, user.Email, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return sendInvalidEmailVerificationLink(w, r)
	}

	user.EmailVerified = true
	go addUserToCache(user)
	go jobs.LogInfo(verify_email, user.Email, user.ID, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Email verified successfully")))
	return nil
}

func resendVerificationEmail(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.ResendVerificationReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	email := normalizeEmail(reqBody.Email)
	genericMessage := i18n.ToLocalStringCtx(r.Context(), "If an account with that email exists, a verification link has been sent")

	// same generic response while cooling down, checked before the lookup so the throttle cannot enumerate accounts.
	if !authn.AllowVerificationEmail(email) {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserByEmail(r.Context(), email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			go jobs.LogErrorFor(resend_verification_email, email, uuid.Nil, repository.UserObjectType, err)
			return httpx.NewError(http.StatusInternalServerError)
		}
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || user.EmailVerified {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password)
	if err != nil {
		go jobs.LogErrorFor(resend_verification_email, user.Email, uuid.Nil, repository.UserObjectType, err)
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	sendEmailVerification(user, token, resend_verification_email)
	go jobs.LogInfo(resend_verification_email, user.Email, user.ID, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
	return nil
}

// sendEmailVerification is best-effort: failures are logged, never surfaced, so it cannot reveal account existence.
func sendEmailVerification(user repository.User, token string, event string) {
	go func() {
		pgConn, err := dbx.GetPostgresDB()
		if err != nil {
			return
		}
		if err := mailer.Enqueue(context.Background(), repository.New(pgConn), mailer.EmailVerifyEmailToUser(
			user.Locale,
			user.Email,
			user.Name,
			emailVerificationLink(token),
		)); err != nil {
			jobs.LogErrorFor(event, user.Email, uuid.Nil, repository.UserObjectType, err)
		}
	}()
}

// sendInvalidEmailVerificationLink answers every bad-token case identically to hide expiry, reuse or deleted user.
func sendInvalidEmailVerificationLink(w http.ResponseWriter, r *http.Request) error {
	httpx.SendJSON(w, http.StatusBadRequest, contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: i18n.ToLocalStringCtx(r.Context(), "Invalid or expired verification link"),
	})
	return nil
}
