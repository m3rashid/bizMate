package auth

import (
	"context"
	"errors"
	"time"

	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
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

type accountUser struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	Phone            string    `json:"phone"`
	Avatar           string    `json:"avatar"`
	Locale           string    `json:"locale"`
	Provider         string    `json:"provider"`
	TwoFactorEnabled bool      `json:"twoFactorEnabled"`
	// remaining unused recovery codes; zero when 2FA is off
	RecoveryCodesRemaining int64 `json:"recoveryCodesRemaining"`
	PasskeysEnabled        bool  `json:"passkeysEnabled"`
}

func toAccountUser(user repository.User) accountUser {
	return accountUser{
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

func getAccount(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}

	account := toAccountUser(user)
	account.PasskeysEnabled = utils.Env.PasskeysEnabled
	if user.TwoFactorEnabled {
		if remaining, err := queries.CountUnusedRecoveryCodes(ctx.Context(), userId); err == nil {
			account.RecoveryCodesRemaining = remaining
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(account, i18n.ToLocalString(ctx, "Account fetched successfully")),
	)
}

type updateAccountProfileReq struct {
	Name   string `json:"name" validate:"required,min=1,max=50"`
	Phone  string `json:"phone" validate:"max=15"`
	Avatar string `json:"avatar" validate:"max=500"`
	Locale string `json:"locale" validate:"required,oneof=en hi ur"`
}

func updateAccountProfile(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := updateAccountProfileReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.UpdateUserProfile(ctx.Context(), repository.UpdateUserProfileParams{
		ID:     userId,
		Name:   reqBody.Name,
		Phone:  reqBody.Phone,
		Avatar: reqBody.Avatar,
		Locale: i18n.MatchLang(reqBody.Locale),
	})
	if err != nil {
		go utils.LogError(update_profile, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go addUserToCache(user)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(toAccountUser(user), i18n.ToLocalString(ctx, "Profile updated successfully")),
	)
}

type changePasswordReq struct {
	CurrentPassword string `json:"currentPassword" validate:"required,min=8,max=72"`
	NewPassword     string `json:"newPassword" validate:"required,min=8,max=72"`
}

func changePassword(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := changePasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if passwordExceedsBcryptLimit(reqBody.NewPassword) {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Password must be at most 72 characters"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "This account does not use a password"))
	}
	if !comparePasswords(user.Password, reqBody.CurrentPassword) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Current password is incorrect"))
	}

	password, err := hashPassword(reqBody.NewPassword)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	rows, err := queries.UpdateUserPassword(ctx.Context(), repository.UpdateUserPasswordParams{
		ID:          user.ID,
		Password:    password,
		OldPassword: user.Password,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "Password changed meanwhile, try again"))
	}

	// revoke every other device; the current one keeps working with a re-minted token
	if err := queries.RevokeOtherUserSessions(ctx.Context(), repository.RevokeOtherUserSessionsParams{
		UserID: userId,
		ID:     utils.GetSessionIdFromCtx(ctx),
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	oauthdomain.RevokeConnectionsForUser(ctx.Context(), queries, userId)

	updated, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	go addUserToCache(updated)
	token, err := utils.GenerateJWT(updated.ID, updated.Email, updated.Avatar, updated.TokenVersion, utils.GetSessionIdFromCtx(ctx))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	setTokenCookie(ctx, token)

	go utils.LogInfo(change_password, userEmail, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Password changed successfully")),
	)
}

type changeEmailReq struct {
	Email    string `json:"email" validate:"required,email,min=5,max=254"`
	Password string `json:"password" validate:"required"`
}

func changeEmail(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := changeEmailReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "This account does not use a password"))
	}
	if !comparePasswords(user.Password, reqBody.Password) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Password is incorrect"))
	}

	newEmail := normalizeEmail(reqBody.Email)
	if newEmail == user.Email {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "This is already your email address"))
	}

	rows, err := queries.UpdateUserEmail(ctx.Context(), repository.UpdateUserEmailParams{
		ID:       user.ID,
		Email:    newEmail,
		Password: user.Password,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "That email address is already in use"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "Password changed meanwhile, try again"))
	}

	if err := queries.RevokeAllUserSessions(ctx.Context(), userId); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	removeCookie(ctx)

	// the new address has not been proven: it must verify before the account can log in again
	updated, err := queries.GetUserById(ctx.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
		if token, err := generateEmailVerificationToken(updated.ID, updated.Email, updated.Password); err == nil {
			sendEmailVerification(updated, token, change_email)
		}
	}

	go utils.LogInfo(change_email, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"new_email": newEmail})
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Check your new inbox to verify the address, then log in again")),
	)
}

type deleteAccountReq struct {
	Password string `json:"password"`
}

func deleteAccount(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := deleteAccountReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if err := checkReauth(ctx, queries, user, reqBody.Password); err != nil {
		return err
	}

	ownedWorkspaces, err := queries.CountWorkspacesOwnedByUser(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if ownedWorkspaces > 0 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Transfer or delete the workspaces you own first"))
	}

	if rows, err := queries.SoftDeleteUser(ctx.Context(), userId); err != nil || rows == 0 {
		go utils.LogError(delete_account, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "could not delete user"})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.RevokeAllUserSessions(ctx.Context(), userId); err != nil {
		go utils.LogError(delete_account, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}

	removeCookie(ctx)
	go utils.LogInfo(delete_account, userEmail, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Account deleted")),
	)
}

type accountSession struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"userAgent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Current    bool      `json:"current"`
}

func getAccountSessions(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	sessions, err := repository.New(pgConn).ListUserSessions(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	currentSessionId := utils.GetSessionIdFromCtx(ctx)
	result := make([]accountSession, len(sessions))
	for i, session := range sessions {
		result[i] = accountSession{
			ID:         session.ID,
			UserAgent:  session.UserAgent,
			IP:         session.Ip,
			CreatedAt:  session.CreatedAt.Time,
			LastSeenAt: session.LastSeenAt.Time,
			Current:    session.ID == currentSessionId,
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(result, i18n.ToLocalString(ctx, "Sessions fetched successfully")),
	)
}

type revokeSessionReq struct {
	SessionId uuid.UUID `json:"sessionId" validate:"required"`
}

func revokeAccountSession(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	reqBody := revokeSessionReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	rows, err := repository.New(pgConn).RevokeUserSession(ctx.Context(), repository.RevokeUserSessionParams{
		ID:     reqBody.SessionId,
		UserID: userId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusNotFound)
	}

	if reqBody.SessionId == utils.GetSessionIdFromCtx(ctx) {
		removeCookie(ctx)
	}

	go utils.LogInfo(revoke_session, utils.GetUserEmailFromCtx(ctx), uuid.Nil, repository.UserObjectType, repository.LogData{"session_id": reqBody.SessionId.String()})
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Session revoked")),
	)
}

type twoFactorPasswordReq struct {
	Password string `json:"password"`
}

type twoFactorCodeReq struct {
	Code string `json:"code" validate:"required"`
}

func checkAccountPassword(ctx *fiber.Ctx, user repository.User, password string) error {
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return nil
	}
	if !comparePasswords(user.Password, password) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Password is incorrect"))
	}
	return nil
}

// checkReauth proves the caller still controls the account before sensitive
// changes: the password for credentials accounts, the second factor for OAuth
// accounts that enabled one. OAuth accounts without 2FA have no local factor.
func checkReauth(ctx *fiber.Ctx, queries *repository.Queries, user repository.User, proof string) error {
	if user.Provider == repository.PROVIDER_CREDENTIALS {
		if !comparePasswords(user.Password, proof) {
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Password is incorrect"))
		}
		return nil
	}
	if user.TwoFactorEnabled {
		if utils.IsLoginLocked(user.Email) {
			return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Too many attempts, try again in some time"))
		}
		if !verifyTwoFactor(ctx.Context(), queries, user, proof) {
			utils.RecordLoginFailure(user.Email)
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid two-factor code"))
		}
		utils.RecordLoginSuccess(user.Email)
	}
	return nil
}

func setupTwoFactor(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	reqBody := twoFactorPasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if user.TwoFactorEnabled {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Two-factor authentication is already enabled"))
	}
	if err := checkAccountPassword(ctx, user, reqBody.Password); err != nil {
		return err
	}

	secret, uri, err := generateTwoFactorSecret(user.Email)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	encrypted, err := encryptTwoFactorSecret(secret)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.SetUserTwoFactorSecret(ctx.Context(), repository.SetUserTwoFactorSecretParams{
		ID:              userId,
		TwoFactorSecret: &encrypted,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(setup_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(fiber.Map{"secret": secret, "otpauthUri": uri}, i18n.ToLocalString(ctx, "Scan or enter the secret in your authenticator app")),
	)
}

func enableTwoFactor(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	reqBody := twoFactorCodeReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if user.TwoFactorEnabled {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Two-factor authentication is already enabled"))
	}
	if user.TwoFactorSecret == nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Start the two-factor setup first"))
	}

	secret, err := decryptTwoFactorSecret(*user.TwoFactorSecret)
	if err != nil || !verifyTOTP(secret, reqBody.Code, time.Now()) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid two-factor code"))
	}

	codes, err := rotateRecoveryCodes(ctx.Context(), pgConn, queries, userId, true)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	updated, err := queries.GetUserById(ctx.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(ctx.Context(), queries, userId)
	go sendTwoFactorStatusEmail(user, true)
	go utils.LogInfo(enable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(fiber.Map{"recoveryCodes": codes}, i18n.ToLocalString(ctx, "Two-factor authentication enabled")),
	)
}

func disableTwoFactor(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	reqBody := twoFactorPasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if err := checkReauth(ctx, queries, user, reqBody.Password); err != nil {
		return err
	}
	if !user.TwoFactorEnabled {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Two-factor authentication is not enabled"))
	}

	if err := queries.DisableUserTwoFactor(ctx.Context(), userId); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.DeleteRecoveryCodes(ctx.Context(), userId); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	removeTrustedDeviceCookie(ctx)

	updated, err := queries.GetUserById(ctx.Context(), userId)
	if err == nil {
		go addUserToCache(updated)
	}

	oauthdomain.RevokeConnectionsForUser(ctx.Context(), queries, userId)
	go sendTwoFactorStatusEmail(user, false)
	go utils.LogInfo(disable_2fa, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Two-factor authentication disabled")),
	)
}

// sendTwoFactorStatusEmail warns the account owner whenever 2FA changes; a
// missing mailer must not break the change itself.
func sendTwoFactorStatusEmail(user repository.User, enabled bool) {
	if utils.Env.MailerEmail == "" {
		return
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return
	}
	if err := mailer.Enqueue(context.Background(), repository.New(pgConn), mailer.EmailTwoFactorStatusToUser(user.Locale, user.Email, user.Name, enabled)); err != nil {
		utils.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}
}

// rotateRecoveryCodes atomically replaces every recovery code, optionally
// enabling 2FA in the same transaction, so a failure can never leave an
// account with 2FA on and no codes (or old codes still valid).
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

func regenerateRecoveryCodes(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	reqBody := twoFactorPasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if !user.TwoFactorEnabled {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Two-factor authentication is not enabled"))
	}
	if err := checkReauth(ctx, queries, user, reqBody.Password); err != nil {
		return err
	}

	codes, err := rotateRecoveryCodes(ctx.Context(), pgConn, queries, userId, false)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(regenerate_recovery_codes, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(fiber.Map{"recoveryCodes": codes}, i18n.ToLocalString(ctx, "Recovery codes regenerated")),
	)
}

type twoFactorLoginReq struct {
	Challenge string `json:"challenge" validate:"required"`
	Code      string `json:"code" validate:"required"`
	// skip the code on this browser for 30 days
	RememberDevice bool `json:"rememberDevice"`
}

func twoFactorLogin(ctx *fiber.Ctx) error {
	reqBody := twoFactorLoginReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
	}
	if utils.IsLoginLocked(email) {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Too many attempts, try again in some time"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !user.TwoFactorEnabled {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Two-factor authentication is not enabled"))
	}
	if !twoFactorChallengeMatches(user, email, tokenVersion) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
	}

	if !verifyTwoFactor(ctx.Context(), queries, user, reqBody.Code) && !verifyEmailOtp(ctx, queries, user, reqBody.Code) {
		utils.RecordLoginFailure(email)
		go utils.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType)
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid two-factor code"))
	}

	if reqBody.RememberDevice {
		// a trusted device is a convenience, never a reason to fail the login
		if token, err := generateTrustedDeviceToken(user); err == nil {
			setTrustedDeviceCookie(ctx, token)
		}
	}

	if err := startSession(ctx, queries, user); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	utils.RecordLoginSuccess(user.Email)
	updateUserLocale(ctx, queries, &user)
	go utils.LogInfo(user_login, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(toPartialUser(user), i18n.ToLocalString(ctx, "User logged in successfully")),
	)
}
