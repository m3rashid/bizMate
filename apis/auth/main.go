package auth

import (
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	initOAuthProviders()

	utils.Route(mux, "GET "+initialRoute+"/user", utils.Handler(getUser), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/check", utils.Handler(checkAuth), utils.CheckAuthWithWorkspace)

	utils.Route(mux, "POST "+initialRoute+"/logout", utils.Handler(logout))
	utils.Route(mux, "POST "+initialRoute+"/login", utils.Handler(credentialsLogin))
	utils.Route(mux, "POST "+initialRoute+"/register", utils.Handler(credentialsRegister))
	utils.Route(mux, "POST "+initialRoute+"/forgot-password", utils.Handler(forgotPassword))
	utils.Route(mux, "POST "+initialRoute+"/reset-password", utils.Handler(resetPassword))
	utils.Route(mux, "POST "+initialRoute+"/verify-email", utils.Handler(verifyEmail))
	utils.Route(mux, "POST "+initialRoute+"/resend-verification", utils.Handler(resendVerificationEmail))

	utils.Route(mux, "GET "+initialRoute+"/workspaces", utils.Handler(getWorkspaces), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/{workspaceId}/check-workspace", utils.Handler(checkWorkspace))
	utils.Route(mux, "POST "+initialRoute+"/workspaces/create", utils.Handler(createWorkspace), utils.CheckAuthWithoutWorkspace)

	utils.Route(mux, "POST "+initialRoute+"/login/2fa", utils.Handler(twoFactorLogin))
	utils.Route(mux, "POST "+initialRoute+"/login/2fa/email", utils.Handler(requestEmailOtp))
	utils.Route(mux, "POST "+initialRoute+"/login/2fa/passkey/begin", utils.Handler(beginPasskeyLogin))
	utils.Route(mux, "POST "+initialRoute+"/login/2fa/passkey/finish", utils.Handler(finishPasskeyLogin))
	utils.Route(mux, "POST "+initialRoute+"/login/passkey/begin", utils.Handler(beginPasskeyPrimaryLogin))
	utils.Route(mux, "POST "+initialRoute+"/login/passkey/finish", utils.Handler(finishPasskeyPrimaryLogin))
	utils.Route(mux, "GET "+initialRoute+"/public-config", utils.Handler(publicConfig))

	utils.Route(mux, "GET "+initialRoute+"/account", utils.Handler(getAccount), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/profile", utils.Handler(updateAccountProfile), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/password", utils.Handler(changePassword), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/email", utils.Handler(changeEmail), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/delete", utils.Handler(deleteAccount), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/account/sessions", utils.Handler(getAccountSessions), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/account/security-activity", utils.Handler(getSecurityActivity), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/sessions/revoke", utils.Handler(revokeAccountSession), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/2fa/setup", utils.Handler(setupTwoFactor), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/2fa/enable", utils.Handler(enableTwoFactor), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/2fa/disable", utils.Handler(disableTwoFactor), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/2fa/recovery-codes", utils.Handler(regenerateRecoveryCodes), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/account/passkeys", utils.Handler(listPasskeys), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/passkeys/register/begin", utils.Handler(beginPasskeyRegistration), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/passkeys/register/finish", utils.Handler(finishPasskeyRegistration), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/account/passkeys/delete", utils.Handler(deletePasskey), utils.CheckAuthWithoutWorkspace)

	utils.Route(mux, "GET "+initialRoute+"/{provider}", utils.Handler(beginAuth))
	utils.Route(mux, "GET "+initialRoute+"/{provider}/callback", utils.Handler(authCallback))

	utils.Route(mux, "POST "+initialRoute+"/invites/respond", utils.Handler(acceptOrRejectWorkspaceInvite), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/invites/resend", utils.Handler(resendWorkspaceInvite), utils.CheckAuthWithoutWorkspace)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/update",
		utils.Handler(updateWorkspace),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/delete",
		utils.Handler(deleteWorkspace),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/transfer-ownership",
		utils.Handler(transferWorkspaceOwnership),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelAdmin),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/workspace/leave",
		utils.Handler(leaveWorkspace),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/remove-user",
		utils.Handler(removeUserFromWorkspace),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.UserObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/invites/send",
		utils.Handler(sendWorkspaceInvite),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceInviteObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workspaceId}/invites/revoke",
		utils.Handler(revokeWorkspaceInvite),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceInviteObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/{workspaceId}/invites",
		utils.Handler(getWorkspaceInvitesForWorkspace),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceInviteObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/invites/all", utils.Handler(getWorkspaceInvites), utils.CheckAuthWithoutWorkspace)

	utils.Route(
		mux,
		"GET "+initialRoute+"/{workspaceId}/users/all",
		utils.Handler(paginateWorkspaceUsers),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.UserObjectType, repository.PermissionLevelRead),
	)

	// lightweight member lookup for pickers (assignee, recipients): any member
	// can see names, without the user-management permission the list requires
	utils.Route(
		mux,
		"GET "+initialRoute+"/{workspaceId}/members",
		utils.Handler(listWorkspaceMembers),
		utils.CheckAuthWithWorkspace,
	)
}
