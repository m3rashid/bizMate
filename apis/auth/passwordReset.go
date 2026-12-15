package auth

import (
	"context"
	"errors"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func forgotPassword(ctx *fiber.Ctx) error {
	reqBody := contracts.ForgotPasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	email := normalizeEmail(reqBody.Email)
	genericMessage := i18n.ToLocalString(ctx, "If an account with that email exists, a password reset link has been sent")

	// same generic response while cooling down, and checked before the lookup,
	// so the throttle cannot be used to enumerate accounts
	if !utils.AllowPasswordResetEmail(email) {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserByEmail(ctx.Context(), email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			go utils.LogError(
				forgot_password,
				email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"error": err.Error()},
			)
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
	}

	if !canRecoverAccount(user) {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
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
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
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
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
}

func resetPassword(ctx *fiber.Ctx) error {
	reqBody := contracts.ResetPasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	if passwordExceedsBcryptLimit(reqBody.Password) {
		return fiber.NewError(
			fiber.StatusBadRequest,
			i18n.ToLocalString(ctx, "Password must be at most 72 characters"),
		)
	}

	claims, err := parsePasswordResetToken(reqBody.Token)
	if err != nil {
		return sendInvalidPasswordResetLink(ctx)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), claims.userID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sendInvalidPasswordResetLink(ctx)
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || !claims.matchesUser(user) {
		return sendInvalidPasswordResetLink(ctx)
	}

	password, err := hashPassword(reqBody.Password)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	rows, err := queries.UpdateUserPassword(ctx.Context(), repository.UpdateUserPasswordParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	// another request already used this link (or the password changed) between
	// the read and the update: the hash no longer matched, so nothing was written
	if rows == 0 {
		return sendInvalidPasswordResetLink(ctx)
	}

	// the version bump already invalidates old tokens; revoke the rows too so
	// the account page does not keep listing them as active devices
	if err := queries.RevokeAllUserSessions(ctx.Context(), user.ID); err != nil {
		go utils.LogError(reset_password, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
	}

	utils.RecordLoginSuccess(user.Email)
	go utils.LogInfo(reset_password, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Password reset successfully")),
	)
}

// sendInvalidPasswordResetLink answers every bad-token case identically, so a
// caller cannot distinguish expiry, reuse, a deleted user, or a Google account.
func sendInvalidPasswordResetLink(ctx *fiber.Ctx) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: i18n.ToLocalString(ctx, "Invalid or expired reset link"),
	})
}

// canRecoverAccount reports whether a reset link may be sent: only a
// credentials account whose address was proven may recover, otherwise a
// mistyped signup address could hand the account to a stranger.
func canRecoverAccount(user repository.User) bool {
	return user.Provider == repository.PROVIDER_CREDENTIALS && user.EmailVerified
}
