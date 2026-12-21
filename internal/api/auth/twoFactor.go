package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"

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
	"bizMate/internal/services/twofactor"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// verifyTwoFactor accepts a current TOTP code or an unused recovery code.
func verifyTwoFactor(ctx context.Context, queries *repository.Queries, user repository.User, code string) bool {
	if user.TwoFactorSecret != nil {
		if secret, err := twofactor.Decrypt(*user.TwoFactorSecret); err == nil && twofactor.VerifyTOTP(secret, code, time.Now()) {
			return true
		}
	}

	rows, err := queries.ConsumeRecoveryCode(ctx, repository.ConsumeRecoveryCodeParams{
		UserID:   user.ID,
		CodeHash: twofactor.HashRecoveryCode(code),
	})
	return err == nil && rows > 0
}

const twoFactorChallengePurpose = "2fa_login"

type twoFactorChallengeClaims struct {
	Purpose      string `json:"purpose"`
	UserID       string `json:"userId"`
	Email        string `json:"email"`
	TokenVersion int64  `json:"tokenVersion"`
	jwt.RegisteredClaims
}

func generateTwoFactorChallenge(user repository.User) (string, error) {
	claims := twoFactorChallengeClaims{
		Purpose:      twoFactorChallengePurpose,
		UserID:       user.ID.String(),
		Email:        user.Email,
		TokenVersion: user.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return authn.SignClaims(claims, twofactor.ChallengeKey())
}

// twoFactorChallengeMatches rejects challenges minted before an email, password or verification change.
func twoFactorChallengeMatches(user repository.User, email string, tokenVersion int64) bool {
	return user.TokenVersion == tokenVersion && shared.NormalizeEmail(user.Email) == shared.NormalizeEmail(email) && user.EmailVerified
}

func parseTwoFactorChallenge(token string) (uuid.UUID, string, int64, error) {
	claims := &twoFactorChallengeClaims{}
	if err := authn.ParseClaims(token, twofactor.ChallengeKey(), claims); err != nil || claims.Purpose != twoFactorChallengePurpose {
		return uuid.Nil, "", 0, fmt.Errorf("invalid two-factor challenge")
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil || userID == uuid.Nil {
		return uuid.Nil, "", 0, fmt.Errorf("invalid two-factor challenge")
	}
	return userID, claims.Email, claims.TokenVersion, nil
}

func setupTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is already enabled"))
	}
	if err := checkAccountPassword(r, user, reqBody.Password); err != nil {
		return err
	}

	secret, uri, err := twofactor.GenerateSecret(user.Email)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	encrypted, err := twofactor.Encrypt(secret)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.SetUserTwoFactorSecret(r.Context(), repository.SetUserTwoFactorSecretParams{
		ID:              userId,
		TwoFactorSecret: &encrypted,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(setup_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.TwoFactorSetup{Secret: secret, OtpauthUri: uri}, i18n.ToLocalStringCtx(r.Context(), "Scan or enter the secret in your authenticator app")))
	return nil
}

func enableTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorCodeReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is already enabled"))
	}
	if user.TwoFactorSecret == nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Start the two-factor setup first"))
	}

	secret, err := twofactor.Decrypt(*user.TwoFactorSecret)
	if err != nil || !twofactor.VerifyTOTP(secret, reqBody.Code, time.Now()) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid two-factor code"))
	}

	codes, err := rotateRecoveryCodes(r.Context(), queries, userId, true)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	updated, err := queries.GetUserById(r.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)
	go sendTwoFactorStatusEmail(queries, user, true)
	go jobs.LogInfo(enable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.RecoveryCodes{RecoveryCodes: codes}, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication enabled")))
	return nil
}

func disableTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}
	if !user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is not enabled"))
	}

	if err := queries.DisableUserTwoFactor(r.Context(), userId); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.DeleteRecoveryCodes(r.Context(), userId); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	removeTrustedDeviceCookie(w)

	updated, err := queries.GetUserById(r.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)
	go sendTwoFactorStatusEmail(queries, user, false)
	go jobs.LogInfo(disable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication disabled")))
	return nil
}

// sendTwoFactorStatusEmail warns the owner on 2FA changes; a missing mailer must not break the change itself.
func sendTwoFactorStatusEmail(queries *repository.Queries, user repository.User, enabled bool) {
	if env.Env.MailerEmail == "" {
		return
	}
	if err := mailer.Enqueue(context.Background(), queries, mailer.EmailTwoFactorStatusToUser(user.Locale, user.Email, user.Name, enabled)); err != nil {
		jobs.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
}

// rotateRecoveryCodes atomically replaces recovery codes (2FA optional) so failure never leaves 2FA on with no codes.
func rotateRecoveryCodes(ctx context.Context, queries *repository.Queries, userId uuid.UUID, enable bool) ([]string, error) {
	codes, err := twofactor.GenerateRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := queries.WithinTx(ctx, func(txQueries *repository.Queries) error {
		if err := txQueries.DeleteRecoveryCodes(ctx, userId); err != nil {
			return err
		}
		for _, code := range codes {
			if err := txQueries.CreateRecoveryCode(ctx, repository.CreateRecoveryCodeParams{
				UserID:   userId,
				CodeHash: twofactor.HashRecoveryCode(code),
			}); err != nil {
				return err
			}
		}
		if enable {
			if err := txQueries.EnableUserTwoFactor(ctx, userId); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return codes, nil
}

func regenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if !user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is not enabled"))
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}

	codes, err := rotateRecoveryCodes(r.Context(), queries, userId, false)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(regenerate_recovery_codes, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.RecoveryCodes{RecoveryCodes: codes}, i18n.ToLocalStringCtx(r.Context(), "Recovery codes regenerated")))
	return nil
}
