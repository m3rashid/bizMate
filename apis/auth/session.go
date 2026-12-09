package auth

import (
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

// startSession records a revocable session row and sets the signed cookie that
// names it. Every login path goes through here so every token can be revoked.
func startSession(ctx *fiber.Ctx, queries *repository.Queries, user repository.User) error {
	sessionId, err := utils.GenerateUuidV7()
	if err != nil {
		return err
	}

	if err := queries.CreateUserSession(ctx.Context(), repository.CreateUserSessionParams{
		ID:        sessionId,
		UserID:    user.ID,
		UserAgent: ctx.Get(fiber.HeaderUserAgent),
		Ip:        utils.GetDeviceIP(ctx),
	}); err != nil {
		return err
	}

	token, err := utils.GenerateJWT(user.ID, user.Email, user.Avatar, user.TokenVersion, sessionId)
	if err != nil {
		return err
	}

	setTokenCookie(ctx, token)
	return nil
}
