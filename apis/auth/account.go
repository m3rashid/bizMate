package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/env"
	"bizMate/httpx"
	"bizMate/jobs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	update_profile            = "update_profile"
	change_password           = "change_password"
	change_email              = "change_email"
	delete_account            = "delete_account"
	revoke_session            = "revoke_session"
	setup_2fa                 = "setup_2fa"
	enable_2fa                = "enable_2fa"
	disable_2fa               = "disable_2fa"
	regenerate_recovery_codes = "regenerate_recovery_codes"
	two_factor_login          = "two_factor_login"
)

func toAccountUser(user repository.User) contracts.AccountUser {
	return contracts.AccountUser{
		ID:               user.ID,
		Name:             user.Name,
		Email:            user.Email,
		Phone:            user.Phone,
		Avatar:           user.Avatar,
		Locale:           user.Locale,
		Provider:         user.Provider,
		TwoFactorEnabled: user.TwoFactorEnabled,
	}
}

func getAccount(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}

	account := toAccountUser(user)
	account.PasskeysEnabled = env.Env.PasskeysEnabled
	if user.TwoFactorEnabled {
		if remaining, err := queries.CountUnusedRecoveryCodes(r.Context(), userId); err == nil {
			account.RecoveryCodesRemaining = remaining
		}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(account, i18n.ToLocalStringCtx(r.Context(), "Account fetched successfully")))
	return nil
}

func updateAccountProfile(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.UpdateAccountProfileReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.UpdateUserProfile(r.Context(), repository.UpdateUserProfileParams{
		ID:     userId,
		Name:   reqBody.Name,
		Phone:  reqBody.Phone,
		Avatar: reqBody.Avatar,
		Locale: i18n.MatchLang(reqBody.Locale),
	})
	if err != nil {
		go jobs.LogError(update_profile, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go addUserToCache(user)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toAccountUser(user), i18n.ToLocalStringCtx(r.Context(), "Profile updated successfully")))
	return nil
}

func changePassword(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.ChangePasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if passwordExceedsBcryptLimit(reqBody.NewPassword) {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Password must be at most 72 characters"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This account does not use a password"))
	}
	if !comparePasswords(user.Password, reqBody.CurrentPassword) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Current password is incorrect"))
	}

	password, err := hashPassword(reqBody.NewPassword)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	rows, err := queries.UpdateUserPassword(r.Context(), repository.UpdateUserPasswordParams{
		ID:          user.ID,
		Password:    password,
		OldPassword: user.Password,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "Password changed meanwhile, try again"))
	}

	// revoke every other device; the current one keeps working with a re-minted token
	if err := queries.RevokeOtherUserSessions(r.Context(), repository.RevokeOtherUserSessionsParams{
		UserID: userId,
		ID:     authn.SessionIDFromContext(r.Context()),
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)

	updated, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	go addUserToCache(updated)
	token, err := authn.GenerateJWT(updated.ID, updated.Email, updated.Avatar, updated.TokenVersion, authn.SessionIDFromContext(r.Context()))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	setTokenCookie(w, token)

	go jobs.LogInfo(change_password, userEmail, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Password changed successfully")))
	return nil
}

func changeEmail(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.ChangeEmailReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This account does not use a password"))
	}
	if !comparePasswords(user.Password, reqBody.Password) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Password is incorrect"))
	}

	newEmail := normalizeEmail(reqBody.Email)
	if newEmail == user.Email {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This is already your email address"))
	}

	rows, err := queries.UpdateUserEmail(r.Context(), repository.UpdateUserEmailParams{
		ID:       user.ID,
		Email:    newEmail,
		Password: user.Password,
	})
	if err != nil {
		if dbx.IsUniqueViolation(err) {
			return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "That email address is already in use"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "Password changed meanwhile, try again"))
	}

	// activity logs are keyed by email: re-key them so the history survives the change. Best-effort, never blocks the change.
	if mongoConn, err := dbx.GetMongoDB(); err == nil {
		if err := repository.UpdateActivityUserEmail(r.Context(), mongoConn, user.Email, newEmail); err != nil {
			go jobs.LogError(change_email, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "activity email re-key failed: " + err.Error()})
		}
	}

	if err := queries.RevokeAllUserSessions(r.Context(), userId); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	removeCookie(w)

	// the new address has not been proven: it must verify before the account can log in again
	updated, err := queries.GetUserById(r.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
		if token, err := generateEmailVerificationToken(updated.ID, updated.Email, updated.Password); err == nil {
			sendEmailVerification(updated, token, change_email)
		}
	}

	go jobs.LogInfo(change_email, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"new_email": newEmail})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Check your new inbox to verify the address, then log in again")))
	return nil
}

func deleteAccount(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.DeleteAccountReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}

	ownedWorkspaces, err := queries.CountWorkspacesOwnedByUser(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if ownedWorkspaces > 0 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Transfer or delete the workspaces you own first"))
	}

	if rows, err := queries.SoftDeleteUser(r.Context(), userId); err != nil || rows == 0 {
		go jobs.LogError(delete_account, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "could not delete user"})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.RevokeAllUserSessions(r.Context(), userId); err != nil {
		go jobs.LogError(delete_account, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
	// external agent connections are not sessions: their OAuth tokens would survive the soft delete and keep acting.
	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)

	removeCookie(w)
	go jobs.LogInfo(delete_account, userEmail, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Account deleted")))
	return nil
}

func getAccountSessions(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	sessions, err := repository.New(pgConn).ListUserSessions(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	currentSessionId := authn.SessionIDFromContext(r.Context())
	result := make([]contracts.AccountSession, len(sessions))
	for i, session := range sessions {
		result[i] = contracts.AccountSession{
			ID:         session.ID,
			UserAgent:  session.UserAgent,
			IP:         session.Ip,
			CreatedAt:  session.CreatedAt.Time,
			LastSeenAt: session.LastSeenAt.Time,
			Current:    session.ID == currentSessionId,
		}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(result, i18n.ToLocalStringCtx(r.Context(), "Sessions fetched successfully")))
	return nil
}

func revokeAccountSession(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.RevokeSessionReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	rows, err := repository.New(pgConn).RevokeUserSession(r.Context(), repository.RevokeUserSessionParams{
		ID:     reqBody.SessionId,
		UserID: userId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusNotFound)
	}

	if reqBody.SessionId == authn.SessionIDFromContext(r.Context()) {
		removeCookie(w)
	}

	go jobs.LogInfo(revoke_session, authn.UserEmailFromContext(r.Context()), uuid.Nil, repository.UserObjectType, repository.LogData{"session_id": reqBody.SessionId.String()})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Session revoked")))
	return nil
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

func setupTwoFactor(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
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

	secret, uri, err := generateTwoFactorSecret(user.Email)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	encrypted, err := encryptTwoFactorSecret(secret)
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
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

	secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret)
	if err != nil || !verifyTOTP(secret, reqBody.Code, time.Now()) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid two-factor code"))
	}

	codes, err := rotateRecoveryCodes(r.Context(), pgConn, queries, userId, true)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	updated, err := queries.GetUserById(r.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(r.Context(), queries, userId)
	go sendTwoFactorStatusEmail(user, true)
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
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
	go sendTwoFactorStatusEmail(user, false)
	go jobs.LogInfo(disable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication disabled")))
	return nil
}

// sendTwoFactorStatusEmail warns the owner on 2FA changes; a missing mailer must not break the change itself.
func sendTwoFactorStatusEmail(user repository.User, enabled bool) {
	if env.Env.MailerEmail == "" {
		return
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return
	}
	if err := mailer.Enqueue(context.Background(), repository.New(pgConn), mailer.EmailTwoFactorStatusToUser(user.Locale, user.Email, user.Name, enabled)); err != nil {
		jobs.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
}

// rotateRecoveryCodes atomically replaces recovery codes (2FA optional) so failure never leaves 2FA on with no codes.
func rotateRecoveryCodes(ctx context.Context, pool *pgxpool.Pool, queries *repository.Queries, userId uuid.UUID, enable bool) ([]string, error) {
	codes, err := generateRecoveryCodes()
	if err != nil {
		return nil, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	txQueries := queries.WithTx(tx)
	if err := txQueries.DeleteRecoveryCodes(ctx, userId); err != nil {
		return nil, err
	}
	for _, code := range codes {
		if err := txQueries.CreateRecoveryCode(ctx, repository.CreateRecoveryCodeParams{
			UserID:   userId,
			CodeHash: hashRecoveryCode(code),
		}); err != nil {
			return nil, err
		}
	}
	if enable {
		if err := txQueries.EnableUserTwoFactor(ctx, userId); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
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

	codes, err := rotateRecoveryCodes(r.Context(), pgConn, queries, userId, false)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(regenerate_recovery_codes, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.RecoveryCodes{RecoveryCodes: codes}, i18n.ToLocalStringCtx(r.Context(), "Recovery codes regenerated")))
	return nil
}

func twoFactorLogin(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.TwoFactorLoginReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	if authn.IsLoginLocked(email) {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is not enabled"))
	}
	if !twoFactorChallengeMatches(user, email, tokenVersion) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}

	if !verifyTwoFactor(r.Context(), queries, user, reqBody.Code) && !verifyEmailOtp(r, queries, user, reqBody.Code) {
		authn.RecordLoginFailure(email)
		go jobs.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType)
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid two-factor code"))
	}

	if reqBody.RememberDevice {
		// a trusted device is a convenience, never a reason to fail the login
		if token, err := generateTrustedDeviceToken(user); err == nil {
			setTrustedDeviceCookie(w, token)
		}
	}

	if err := startSession(w, r, queries, user); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	authn.RecordLoginSuccess(user.Email)
	updateUserLocale(r, queries, &user)
	go jobs.LogInfo(user_login, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}
