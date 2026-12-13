package mailer

import (
	"bizMate/repository"
)

func EmailVerificationWithOtpToUser(lang, recipientEmail, recipientName, otp string) Mail {
	emailSubject := tr(lang, "Your OTP for email verification on Bizmate", nil)
	emailBody := emailVerificationWithOtpToUserPartial(lang, recipientName, otp)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailLoginCodeToUser(lang, recipientEmail, recipientName, code string) Mail {
	emailSubject := tr(lang, "Your Bizmate login code", nil)
	emailBody := loginCodeToUserPartial(lang, recipientName, code)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailTwoFactorStatusToUser(lang, recipientEmail, recipientName string, enabled bool) Mail {
	subjectKey := "Two-factor authentication was turned off"
	if enabled {
		subjectKey = "Two-factor authentication was turned on"
	}
	emailSubject := tr(lang, subjectKey, nil)
	emailBody := twoFactorStatusToUserPartial(lang, recipientName, enabled)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailRolesUpdateToUser(
	lang string,
	recipientEmail string,
	recipientName string,
	workspaceName string,
	newRoles []string,
) Mail {
	emailSubject := tr(lang, "Your roles on {{.Workspace}} have been updated", map[string]interface{}{"Workspace": workspaceName})
	emailBody := rolesUpdateToUserPartial(lang, recipientName, workspaceName, newRoles)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailPermissionsUpdateToUser(
	lang string,
	recipientEmail string,
	recipientName string,
	workspaceName string,
	barePermissions []repository.BarePermission,
) Mail {
	emailSubject := tr(lang, "Your permissions on {{.Workspace}} have been updated", map[string]interface{}{"Workspace": workspaceName})
	emailBody := permissionsUpdateToUserPartial(lang, recipientName, workspaceName, barePermissions)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailWorkspaceInvitationRequestToUser(
	lang string,
	recipientEmail string,
	ownerName string,
	workspaceName string,
	invitationLink string,
) Mail {
	emailSubject := tr(lang, "You have been invited to a new workspace on Bizmate", nil)
	emailBody := workspaceInvitationRequestToUserPartial(lang, recipientEmail, ownerName, workspaceName, invitationLink)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailWorkspaceInvitationStatusUpdateToAdmin(
	lang string,
	recipientEmail string,
	recipientName string,
	ownerName string,
	workspaceName string,
	accepted bool,
) Mail {
	subjectKey := "{{.Name}} rejected your invitation to {{.Workspace}} workspace"
	if accepted {
		subjectKey = "{{.Name}} accepted your invitation to {{.Workspace}} workspace"
	}
	emailSubject := tr(lang, subjectKey, map[string]interface{}{"Name": recipientName, "Workspace": workspaceName})
	emailBody := workspaceInvitationStatusUpdateToAdminPartial(lang, ownerName, recipientName, workspaceName, accepted)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailRemovedFromWorkspaceStatusUpdateToUser(lang, recipientEmail, recipientName, workspaceName string) Mail {
	emailSubject := tr(lang, "You have been removed from {{.Workspace}}", map[string]interface{}{"Workspace": workspaceName})
	emailBody := removedFromWorkspaceStatusUpdateToUserPartial(lang, recipientName, workspaceName)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailPasswordResetToUser(lang, recipientEmail, recipientName, resetLink string) Mail {
	emailSubject := tr(lang, "Reset your Bizmate password", nil)
	emailBody := passwordResetToUserPartial(lang, recipientName, resetLink)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

func EmailVerifyEmailToUser(lang, recipientEmail, recipientName, verifyLink string) Mail {
	emailSubject := tr(lang, "Verify your Bizmate email", nil)
	emailBody := emailVerificationToUserPartial(lang, recipientName, verifyLink)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}

type NotificationDigestItem struct {
	Title string
	Link  string
}

// NotificationDigestToUser batches every queued notification for one user into
// a single email: the digest half of the notification throttle.
func NotificationDigestToUser(lang, recipientEmail, recipientName, workspaceName string, items []NotificationDigestItem) Mail {
	emailSubject := tr(lang, "New notifications in {{.Workspace}}", map[string]interface{}{"Workspace": workspaceName})
	emailBody := notificationDigestToUserPartial(lang, recipientName, workspaceName, items)
	emailHtml := generateTransactionalMailBody(lang, recipientEmail, emailBody)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject,
		BodyHtml: emailHtml,
	}
}
