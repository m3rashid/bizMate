package auth

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"net/url"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/shareed2k/goth_fiber"
)

func beginAuth(ctx *fiber.Ctx) error {
	return goth_fiber.BeginAuthHandler(ctx)
}

func getRedirectUrl(success bool, other ...string) string {
	url := utils.Env.AuthClientCallback + utils.Ternary(success, "?success=true", "?success=false")
	for _, str := range other {
		url = url + "&" + str
	}
	return url
}

func authCallback(ctx *fiber.Ctx) error {
	state := ctx.Query("state")
	if state == "" {
		return ctx.Redirect(getRedirectUrl(false, "error=request_forged"))
	}

	authCallbackUser, err := goth_fiber.CompleteUserAuth(ctx)
	if err != nil {
		return ctx.Redirect(getRedirectUrl(false, "error=auth_failed"))
	}
	authCallbackUser.Email = normalizeEmail(authCallbackUser.Email)

	toCreateNewUser := false

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
	}

	queries := repository.New(pgConn)
	dbUser, err := queries.GetUserByEmail(ctx.Context(), authCallbackUser.Email)
	if err != nil {
		toCreateNewUser = true
	}

	if dbUser.ID == uuid.Nil {
		toCreateNewUser = true
	}

	if !toCreateNewUser && dbUser.Provider != repository.PROVIDER_GOOGLE {
		// email already registered with a password: never hand that account to an OAuth identity
		go utils.LogError(
			user_login,
			authCallbackUser.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "oauth login attempted on credentials account"},
		)
		return ctx.Redirect(getRedirectUrl(false, "error=email_registered_with_password"))
	}

	if toCreateNewUser {
		id, err := utils.GenerateUuidV7()
		if err != nil {
			return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
		}

		_newUser := repository.CreateUserParams{
			ID:           id,
			Email:        authCallbackUser.Email,
			Password:     "",
			Name:         authCallbackUser.Name,
			Provider:     repository.PROVIDER_GOOGLE,
			RefreshToken: authCallbackUser.RefreshToken,
			Phone:        "",
			Avatar:       authCallbackUser.AvatarURL,
			Locale:       i18n.LangFromCtx(ctx),
			// Google already proved the user owns this address
			EmailVerified: true,
		}

		newUser, err := queries.CreateUser(ctx.Context(), _newUser)
		if err != nil {
			go utils.LogError(
				user_register,
				authCallbackUser.Email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"provider": "google", "error": err.Error()},
			)
			return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
		}
		go utils.LogInfo(
			user_register,
			authCallbackUser.Email,
			newUser.ID,
			repository.UserObjectType,
			repository.LogData{"provider": "google"},
		)
		dbUser = newUser
	}

	go addUserToCache(dbUser)
	updateUserLocale(ctx, queries, &dbUser)

	// the OAuth provider proves who the user is, but an enabled second factor
	// must still be asked for: hand the login page a challenge instead of a session
	if dbUser.TwoFactorEnabled && !isTrustedDevice(ctx, dbUser) {
		challenge, err := generateTwoFactorChallenge(dbUser)
		if err != nil {
			return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
		}
		return ctx.Redirect(getRedirectUrl(true, "twoFactorRequired=true", "challenge="+url.QueryEscape(challenge)))
	}

	if err := startSession(ctx, queries, dbUser); err != nil {
		return ctx.Redirect(getRedirectUrl(false, "error=no_token"))
	}

	// the session lives in the httpOnly cookie only — never in a redirect URL
	return ctx.Redirect(getRedirectUrl(true))
}

func logout(ctx *fiber.Ctx) error {
	userEmail := utils.GetUserEmailFromCtx(ctx)

	// the route is public so logout always clears the cookie, but a valid
	// session should also stop being listed as an active device
	if userID, sessionID := utils.ParseSessionFromToken(ctx.Cookies("token")); userID != uuid.Nil && sessionID != uuid.Nil {
		if pgConn, err := utils.GetPostgresDB(); err == nil {
			repository.New(pgConn).RevokeUserSession(ctx.Context(), repository.RevokeUserSessionParams{ID: sessionID, UserID: userID})
		}
	}
	if err := goth_fiber.Logout(ctx); err != nil {
		// a failed goth logout must not kill the server; the cookie is cleared below regardless
		go utils.LogError(
			user_logout,
			userEmail,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
	}

	removeCookie(ctx)
	go utils.LogInfo(user_logout, userEmail, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Logged out successfully")),
	)
}
