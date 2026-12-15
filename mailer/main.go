package mailer

import (
	"strings"

	"bizMate/repository"
)

// subjectSafe strips CR/LF and control characters: subjects interpolate
// user-controlled names (workspace, recipient), which would otherwise break the
// SES request or allow header injection on a lenient gateway.
func subjectSafe(subject string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, subject)
}

// newMail composes both alternatives from one partial: the HTML body and a
// plain-text version for clients that do not render HTML.
func newMail(lang, recipientEmail, emailSubject, emailBody string) Mail {
	emailSubject = subjectSafe(emailSubject)
	return Mail{
		To:       []string{recipientEmail},
		Subject:  emailSubject,
		BodyText: emailSubject + "\n\n" + plainTextFromHtml(emailBody),
		BodyHtml: generateTransactionalMailBody(lang, recipientEmail, emailBody),
	}
}

func EmailLoginCodeToUser(lang, recipientEmail, recipientName, code string) Mail {
	emailSubject := tr(lang, "Your Bizmate login code", nil)
	emailBody := loginCodeToUserPartial(lang, recipientName, code)
	return newMail(lang, recipientEmail, emailSubject, emailBody)
}

func EmailTwoFactorStatusToUser(lang, recipientEmail, recipientName string, enabled bool) Mail {
	subjectKey := "Two-factor authentication was turned off"
	if enabled {
		subjectKey = "Two-factor authentication was turned on"
	}
	emailSubject := tr(lang, subjectKey, nil)
	emailBody := twoFactorStatusToUserPartial(lang, recipientName, enabled)
	return newMail(lang, recipientEmail, emailSubject, emailBody)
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
	return newMail(lang, recipientEmail, emailSubject, emailBody)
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
	return newMail(lang, recipientEmail, emailSubject, emailBody)
}

func EmailWorkspaceInvitationRequestToUser(
	lang string,
	recipientEmail string,
	recipientName string,
	ownerName string,
	workspaceName string,
	invitationLink string,
) Mail {
	emailSubject := tr(lang, "You have been invited to a new workspace on Bizmate", nil)
	emailBody := workspaceInvitationRequestToUserPartial(lang, recipientName, ownerName, workspaceName, invitationLink)
	return newMail(lang, recipientEmail, emailSubject, emailBody)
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
	return newMail(lang, recipientEmail, emailSubject, emailBody)
}

func EmailRemovedFromWorkspaceStatusUpdateToUser(lang, recipientEmail, recipientName, workspaceName string) Mail {
	emailSubject := tr(lang, "You have been removed from {{.Workspace}}", map[string]interface{}{"Workspace": workspaceName})
	emailBody := removedFromWorkspaceStatusUpdateToUserPartial(lang, recipientName, workspaceName)
	return newMail(lang, recipientEmail, emailSubject, emailBody)
}

func EmailPasswordResetToUser(lang, recipientEmail, recipientName, resetLink string) Mail {
	emailSubject := tr(lang, "Reset your Bizmate password", nil)
	emailBody := passwordResetToUserPartial(lang, recipientName, resetLink)
	return newMail(lang, recipientEmail, emailSubject, emailBody)
}

func EmailVerifyEmailToUser(lang, recipientEmail, recipientName, verifyLink string) Mail {
	emailSubject := tr(lang, "Verify your Bizmate email", nil)
	emailBody := emailVerificationToUserPartial(lang, recipientName, verifyLink)
	return newMail(lang, recipientEmail, emailSubject, emailBody)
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
	return newMail(lang, recipientEmail, emailSubject, emailBody)
}
