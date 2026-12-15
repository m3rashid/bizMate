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

func verifyEmail(ctx *fiber.Ctx) error {
	reqBody := contracts.VerifyEmailReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	claims, err := parseEmailVerificationToken(reqBody.Token)
	if err != nil {
		return sendInvalidEmailVerificationLink(ctx)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), claims.userID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sendInvalidEmailVerificationLink(ctx)
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || user.EmailVerified || !claims.matchesUser(user) {
		return sendInvalidEmailVerificationLink(ctx)
	}

	// conditional update: two concurrent clicks can only verify once
	rows, err := queries.MarkUserEmailVerified(ctx.Context(), user.ID)
	if err != nil {
		go utils.LogError(
			verify_email,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return sendInvalidEmailVerificationLink(ctx)
	}

	user.EmailVerified = true
	go addUserToCache(user)
	go utils.LogInfo(verify_email, user.Email, user.ID, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Email verified successfully")),
	)
}

func resendVerificationEmail(ctx *fiber.Ctx) error {
	reqBody := contracts.ResendVerificationReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	email := normalizeEmail(reqBody.Email)
	genericMessage := i18n.ToLocalString(ctx, "If an account with that email exists, a verification link has been sent")

	// same generic response while cooling down, and checked before the lookup,
	// so the throttle cannot be used to enumerate accounts
	if !utils.AllowVerificationEmail(email) {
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
				resend_verification_email,
				email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"error": err.Error()},
			)
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
	}

	if user.Provider != repository.PROVIDER_CREDENTIALS || user.EmailVerified {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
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
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
	}

	sendEmailVerification(user, token, resend_verification_email)
	go utils.LogInfo(resend_verification_email, user.Email, user.ID, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, genericMessage))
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
func sendInvalidEmailVerificationLink(ctx *fiber.Ctx) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: i18n.ToLocalString(ctx, "Invalid or expired verification link"),
	})
}
