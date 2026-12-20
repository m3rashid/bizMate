package auth

import (
	"net/http"

	"bizMate/internal/api/authz"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	oauthservice "bizMate/internal/services/oauth"
	"bizMate/internal/services/passkeys"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	oauthservice.InitLoginProviders()

	httpx.Route(mux, "GET "+initialRoute+"/user", httpx.Handler(getUser), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/check", httpx.Handler(checkAuth), authn.CheckAuthWithWorkspace)

	httpx.Route(mux, "POST "+initialRoute+"/logout", httpx.Handler(logout))
	httpx.Route(mux, "POST "+initialRoute+"/login", httpx.Handler(credentialsLogin))
	httpx.Route(mux, "POST "+initialRoute+"/register", httpx.Handler(credentialsRegister))
	httpx.Route(mux, "POST "+initialRoute+"/forgot-password", httpx.Handler(forgotPassword))
	httpx.Route(mux, "POST "+initialRoute+"/reset-password", httpx.Handler(resetPassword))
	httpx.Route(mux, "POST "+initialRoute+"/verify-email", httpx.Handler(verifyEmail))
	httpx.Route(mux, "POST "+initialRoute+"/resend-verification", httpx.Handler(resendVerificationEmail))

	httpx.Route(mux, "GET "+initialRoute+"/workspaces", httpx.Handler(getWorkspaces), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/{workspaceId}/check-workspace", httpx.Handler(checkWorkspace))
	httpx.Route(mux, "POST "+initialRoute+"/workspaces/create", httpx.Handler(createWorkspace), authn.CheckAuthWithoutWorkspace)

	httpx.Route(mux, "POST "+initialRoute+"/login/2fa", httpx.Handler(twoFactorLogin))
	httpx.Route(mux, "POST "+initialRoute+"/login/2fa/email", httpx.Handler(requestEmailOtp))
	httpx.Route(mux, "POST "+initialRoute+"/login/2fa/passkey/begin", httpx.Handler(beginPasskeyLogin))
	httpx.Route(mux, "POST "+initialRoute+"/login/2fa/passkey/finish", httpx.Handler(finishPasskeyLogin))
	httpx.Route(mux, "POST "+initialRoute+"/login/passkey/begin", httpx.Handler(beginPasskeyPrimaryLogin))
	httpx.Route(mux, "POST "+initialRoute+"/login/passkey/finish", httpx.Handler(finishPasskeyPrimaryLogin))
	httpx.Route(mux, "GET "+initialRoute+"/public-config", httpx.Handler(publicConfig))

	httpx.Route(mux, "GET "+initialRoute+"/account", httpx.Handler(getAccount), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/profile", httpx.Handler(updateAccountProfile), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/password", httpx.Handler(changePassword), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/email", httpx.Handler(changeEmail), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/delete", httpx.Handler(deleteAccount), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/account/sessions", httpx.Handler(getAccountSessions), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/account/security-activity", httpx.Handler(getSecurityActivity), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/sessions/revoke", httpx.Handler(revokeAccountSession), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/2fa/setup", httpx.Handler(setupTwoFactor), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/2fa/enable", httpx.Handler(enableTwoFactor), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/2fa/disable", httpx.Handler(disableTwoFactor), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/2fa/recovery-codes", httpx.Handler(regenerateRecoveryCodes), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/account/passkeys", httpx.Handler(listPasskeys), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/passkeys/register/begin", httpx.Handler(beginPasskeyRegistration), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/passkeys/register/finish", httpx.Handler(finishPasskeyRegistration), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/account/passkeys/delete", httpx.Handler(deletePasskey), authn.CheckAuthWithoutWorkspace)

	httpx.Route(mux, "GET "+initialRoute+"/{provider}", httpx.Handler(beginAuth))
	httpx.Route(mux, "GET "+initialRoute+"/{provider}/callback", httpx.Handler(authCallback))

	httpx.Route(mux, "POST "+initialRoute+"/invites/respond", httpx.Handler(acceptOrRejectWorkspaceInvite), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/invites/resend", httpx.Handler(resendWorkspaceInvite), authn.CheckAuthWithoutWorkspace)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/update",
		httpx.Handler(updateWorkspace),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/delete",
		httpx.Handler(deleteWorkspace),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/transfer-ownership",
		httpx.Handler(transferWorkspaceOwnership),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelAdmin),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/leave",
		httpx.Handler(leaveWorkspace),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/remove-user",
		httpx.Handler(removeUserFromWorkspace),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.UserObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/invites/send",
		httpx.Handler(sendWorkspaceInvite),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.WorkspaceInviteObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/invites/revoke",
		httpx.Handler(revokeWorkspaceInvite),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.WorkspaceInviteObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/{workspaceId}/invites",
		httpx.Handler(getWorkspaceInvitesForWorkspace),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.WorkspaceInviteObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/invites/all", httpx.Handler(getWorkspaceInvites), authn.CheckAuthWithoutWorkspace)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/{workspaceId}/users/all",
		httpx.Handler(paginateWorkspaceUsers),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.UserObjectType, repository.PermissionLevelRead),
	)

	// lightweight member lookup for pickers (assignee, recipients): any member sees names without user-management rights.
	httpx.Route(
		mux,
		"GET "+initialRoute+"/{workspaceId}/members",
		httpx.Handler(listWorkspaceMembers),
		authn.CheckAuthWithWorkspace,
	)
}

func publicConfig(w http.ResponseWriter, r *http.Request) error {
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
		contracts.PublicConfig{
			PasskeysEnabled:    passkeys.Enabled(),
			GoogleOauthEnabled: env.Env.GoogleOauthClientId != "" && env.Env.GoogleOauthClientSecret != "",
		},
		i18n.ToLocalStringCtx(r.Context(), "Public config fetched successfully"),
	))
	return nil
}
