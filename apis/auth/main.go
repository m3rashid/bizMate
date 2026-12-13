package auth

import (
	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/session"
	"github.com/gofiber/storage/memory"
	"github.com/google/uuid"
	"github.com/markbates/goth"
	"github.com/markbates/goth/providers/google"
	"github.com/markbates/goth/providers/openidConnect"
	"github.com/shareed2k/goth_fiber"
)

func Setup(initialRoute string, app *fiber.App) {
	goth_fiber.SessionStore = session.New(session.Config{
		CookiePath:     "/",
		CookieHTTPOnly: true,
		CookieSameSite: "Lax",
		Storage:        memory.New(),
		Expiration:     30 * time.Minute,
		KeyGenerator:   uuid.New().String,
		CookieSecure:   *utils.Env.IsProduction,
	})

	if utils.Env.OAuthIssuerUrl != "" {
		// e2e only: a generic OIDC provider (the mock server) replaces Google.
		// The URLs are derived from the issuer so startup makes no discovery
		// request and the provider works before the mock is fully up.
		issuer := strings.TrimRight(utils.Env.OAuthIssuerUrl, "/")
		provider, err := openidConnect.NewCustomisedURL(
			utils.Env.GoogleOauthClientId,
			utils.Env.GoogleOauthClientSecret,
			utils.Env.GoogleOauthCallbackUrl,
			issuer+"/authorize",
			issuer+"/token",
			issuer,
			issuer+"/userinfo",
			issuer+"/endsession",
			"openid", "email", "profile",
		)
		if err != nil {
			panic(err)
		}
		goth.UseProviders(provider)
	} else {
		goth.UseProviders(
			google.New(
				utils.Env.GoogleOauthClientId,
				utils.Env.GoogleOauthClientSecret,
				utils.Env.GoogleOauthCallbackUrl,
			),
		)
	}

	app.Get(initialRoute+"/user", utils.CheckAuthMiddlewareWithoutWorkspace, getUser)
	app.Get(initialRoute+"/check", utils.CheckAuthMiddlewareWithWorkspace, checkAuth)

	app.Post(initialRoute+"/logout", logout)
	app.Post(initialRoute+"/login", credentialsLogin)
	app.Post(initialRoute+"/register", credentialsRegister)
	app.Post(initialRoute+"/forgot-password", forgotPassword)
	app.Post(initialRoute+"/reset-password", resetPassword)
	app.Post(initialRoute+"/verify-email", verifyEmail)
	app.Post(initialRoute+"/resend-verification", resendVerificationEmail)

	app.Get(initialRoute+"/workspaces", utils.CheckAuthMiddlewareWithoutWorkspace, getWorkspaces)
	app.Get(initialRoute+"/:workspaceId/check-workspace", checkWorkspace)
	app.Post(initialRoute+"/workspaces/create", utils.CheckAuthMiddlewareWithoutWorkspace, createWorkspace)

	app.Post(initialRoute+"/login/2fa", twoFactorLogin)
	app.Post(initialRoute+"/login/2fa/email", requestEmailOtp)
	app.Post(initialRoute+"/login/2fa/passkey/begin", beginPasskeyLogin)
	app.Post(initialRoute+"/login/2fa/passkey/finish", finishPasskeyLogin)
	app.Post(initialRoute+"/login/passkey/begin", beginPasskeyPrimaryLogin)
	app.Post(initialRoute+"/login/passkey/finish", finishPasskeyPrimaryLogin)
	app.Get(initialRoute+"/public-config", publicConfig)

	app.Get(initialRoute+"/account", utils.CheckAuthMiddlewareWithoutWorkspace, getAccount)
	app.Post(initialRoute+"/account/profile", utils.CheckAuthMiddlewareWithoutWorkspace, updateAccountProfile)
	app.Post(initialRoute+"/account/password", utils.CheckAuthMiddlewareWithoutWorkspace, changePassword)
	app.Post(initialRoute+"/account/email", utils.CheckAuthMiddlewareWithoutWorkspace, changeEmail)
	app.Post(initialRoute+"/account/delete", utils.CheckAuthMiddlewareWithoutWorkspace, deleteAccount)
	app.Get(initialRoute+"/account/sessions", utils.CheckAuthMiddlewareWithoutWorkspace, getAccountSessions)
	app.Get(initialRoute+"/account/security-activity", utils.CheckAuthMiddlewareWithoutWorkspace, getSecurityActivity)
	app.Post(initialRoute+"/account/sessions/revoke", utils.CheckAuthMiddlewareWithoutWorkspace, revokeAccountSession)
	app.Post(initialRoute+"/account/2fa/setup", utils.CheckAuthMiddlewareWithoutWorkspace, setupTwoFactor)
	app.Post(initialRoute+"/account/2fa/enable", utils.CheckAuthMiddlewareWithoutWorkspace, enableTwoFactor)
	app.Post(initialRoute+"/account/2fa/disable", utils.CheckAuthMiddlewareWithoutWorkspace, disableTwoFactor)
	app.Post(initialRoute+"/account/2fa/recovery-codes", utils.CheckAuthMiddlewareWithoutWorkspace, regenerateRecoveryCodes)
	app.Get(initialRoute+"/account/passkeys", utils.CheckAuthMiddlewareWithoutWorkspace, listPasskeys)
	app.Post(initialRoute+"/account/passkeys/register/begin", utils.CheckAuthMiddlewareWithoutWorkspace, beginPasskeyRegistration)
	app.Post(initialRoute+"/account/passkeys/register/finish", utils.CheckAuthMiddlewareWithoutWorkspace, finishPasskeyRegistration)
	app.Post(initialRoute+"/account/passkeys/delete", utils.CheckAuthMiddlewareWithoutWorkspace, deletePasskey)

	app.Get(initialRoute+"/:provider", beginAuth)
	app.Get(initialRoute+"/:provider/callback", authCallback)

	app.Post(initialRoute+"/invites/respond", utils.CheckAuthMiddlewareWithoutWorkspace, acceptOrRejectWorkspaceInvite)

	app.Post(
		initialRoute+"/:workspaceId/workspace/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
		updateWorkspace,
	)

	app.Post(
		initialRoute+"/:workspaceId/workspace/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelDelete),
		deleteWorkspace,
	)

	app.Post(
		initialRoute+"/:workspaceId/workspace/transfer-ownership",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelAdmin),
		transferWorkspaceOwnership,
	)

	app.Post(
		initialRoute+"/:workspaceId/workspace/leave",
		utils.CheckAuthMiddlewareWithWorkspace,
		leaveWorkspace,
	)

	app.Post(
		initialRoute+"/:workspaceId/remove-user",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.UserObjectType, repository.PermissionLevelDelete),
		removeUserFromWorkspace,
	)

	app.Post(
		initialRoute+"/:workspaceId/invites/send",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceInviteObjectType, repository.PermissionLevelCreate),
		sendWorkspaceInvite,
	)

	app.Post(
		initialRoute+"/:workspaceId/invites/revoke",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceInviteObjectType, repository.PermissionLevelDelete),
		revokeWorkspaceInvite,
	)

	app.Get(
		initialRoute+"/:workspaceId/invites",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceInviteObjectType, repository.PermissionLevelRead),
		getWorkspaceInvitesForWorkspace,
	)

	app.Get(initialRoute+"/invites/all", utils.CheckAuthMiddlewareWithoutWorkspace, getWorkspaceInvites)

	app.Get(
		initialRoute+"/:workspaceId/users/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.UserObjectType, repository.PermissionLevelRead),
		paginateWorkspaceUsers,
	)

	// lightweight member lookup for pickers (assignee, recipients): any member
	// can see names, without the user-management permission the list requires
	app.Get(
		initialRoute+"/:workspaceId/members",
		utils.CheckAuthMiddlewareWithWorkspace,
		listWorkspaceMembers,
	)
}
