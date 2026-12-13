package mailer

import (
	"bizMate/i18n"
	"bizMate/repository"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
)

func escapeEmailHTML(value string) string {
	return template.HTMLEscapeString(value)
}

var (
	anchorTagPattern = regexp.MustCompile(`(?is)<a[^>]*href="([^"]*)"[^>]*>(.*?)</a>`)
	htmlTagPattern   = regexp.MustCompile(`(?s)<[^>]*>`)
)

// plainTextFromHtml reduces a mail partial to a readable text alternative,
// keeping link targets so a text-only client can still act on the email.
func plainTextFromHtml(body string) string {
	text := anchorTagPattern.ReplaceAllString(body, "$2 ($1)")
	text = htmlTagPattern.ReplaceAllString(text, "\n")
	text = html.UnescapeString(text)
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return strings.Join(lines, "\n")
}

func tr(lang, key string, data map[string]interface{}) string {
	return i18n.ToLocalStringInLang(lang, key, data)
}

func emailVerificationWithOtpToUserPartial(lang, recipientName, otp string) string {
	name := escapeEmailHTML(recipientName)
	otp = escapeEmailHTML(otp)
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%">
					<tbody><tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="center" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:24px;line-height:1;text-align:center;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					</tbody>
				</table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "Your OTP is {{.Otp}}", map[string]interface{}{"Otp": otp}),
		tr(lang, "Please enter this OTP to verify your email address.", nil),
	)
}

func loginCodeToUserPartial(lang, recipientName, code string) string {
	name := escapeEmailHTML(recipientName)
	code = escapeEmailHTML(code)
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%">
					<tbody><tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="center" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:24px;line-height:1;text-align:center;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					</tbody>
				</table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "Your login code is {{.Code}}", map[string]interface{}{"Code": code}),
		tr(lang, "Enter this code to finish signing in. It expires in 10 minutes. If this was not you, change your password.", nil),
	)
}

func twoFactorStatusToUserPartial(lang, recipientName string, enabled bool) string {
	name := escapeEmailHTML(recipientName)
	statusKey := "Two-factor authentication was turned off for your Bizmate account."
	adviceKey := "If you did not do this, your account may be compromised: reset your password and contact support."
	if enabled {
		statusKey = "Two-factor authentication was turned on for your Bizmate account."
		adviceKey = "You will be asked for a code from your authenticator app (or a recovery code) the next time you log in."
	}
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%"><tbody>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
				</tbody></table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, statusKey, nil),
		tr(lang, adviceKey, nil),
	)
}

func rolesUpdateToUserPartial(lang, recipientName, workspaceName string, roles []string) string {
	name := escapeEmailHTML(recipientName)
	workspace := escapeEmailHTML(workspaceName)
	roleList := escapeEmailHTML(strings.Join(roles, ", "))
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%"><tbody>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
				</tbody></table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "Your roles have been updated in the workspace \"{{.Workspace}}\" on Bizmate", map[string]interface{}{"Workspace": workspace}),
		tr(lang, "Your new roles are: {{.Roles}}", map[string]interface{}{"Roles": roleList}),
	)
}

func permissionsUpdateToUserPartial(lang, recipientName, workspaceName string, barePermissions []repository.BarePermission) string {
	allPermissionsStr := make([]string, len(barePermissions))
	for i, permission := range barePermissions {
		allPermissionsStr[i] = tr(lang, string(permission.ObjectType), nil) + " - " + fmt.Sprint(int32(permission.Level))
	}
	permissions := escapeEmailHTML(strings.Join(allPermissionsStr, ", "))
	name := escapeEmailHTML(recipientName)
	workspace := escapeEmailHTML(workspaceName)

	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%"><tbody>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
				</tbody></table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "Your permissions have been updated in the workspace \"{{.Workspace}}\" on Bizmate", map[string]interface{}{"Workspace": workspace}),
		tr(lang, "Your new permissions are: {{.Permissions}}", map[string]interface{}{"Permissions": permissions}),
	)
}

func workspaceInvitationRequestToUserPartial(lang, recipientName, ownerName, workspaceName, invitationLink string) string {
	name := escapeEmailHTML(recipientName)
	owner := escapeEmailHTML(ownerName)
	workspace := escapeEmailHTML(workspaceName)
	link := escapeEmailHTML(invitationLink)
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%">
					<tbody>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="center" style="font-size:0px;padding:10px 25px;word-break:break-word;">
							<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="border-collapse:separate;line-height:100%%;"><tbody><tr>
								<td align="center" bgcolor="#007bff" role="presentation" style="border:none;border-radius:3px;cursor:auto;mso-padding-alt:10px 25px;background:#007bff;" valign="middle">
									<a href="%s" style="display:inline-block;background:#007bff;color:white;font-family:Inter, Helvetica, sans-serif;font-size:13px;font-weight:normal;line-height:120%%;margin:0;text-decoration:none;text-transform:none;padding:10px 25px;mso-padding-alt:0px;border-radius:3px;" target="_blank"> %s </a>
								</td></tr></tbody></table>
							</td></tr></tbody>
						</table>
					</div><!--[if mso | IE]></td></tr></table><![endif]-->
				</td>
			</tr>
		</tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "Hope you are doing well.", nil),
		tr(lang, "{{.Owner}} has invited you to join their workspace \"{{.Workspace}}\" on Bizmate", map[string]interface{}{"Owner": owner, "Workspace": workspace}),
		tr(lang, "To accept this invitation and join the workspace, please click the button below:", nil),
		link,
		tr(lang, "Accept Invitation", nil),
	)
}

func workspaceInvitationStatusUpdateToAdminPartial(lang, ownerName, recipientName, workspaceName string, accepted bool) string {
	name := escapeEmailHTML(recipientName)
	owner := escapeEmailHTML(ownerName)
	workspace := escapeEmailHTML(workspaceName)
	statusKey := "We regret to inform you that {{.Name}} has declined the invitation to join your workspace."
	furtherKey := "If you'd like to extend another invitation with {{.Name}} in the future, you can do so from your workspace settings."
	if accepted {
		statusKey = "Good news! {{.Name}} has accepted your invitation and joined your workspace."
		furtherKey = "You can now collaborate with {{.Name}} in your workspace."
	}
	data := map[string]interface{}{"Name": name}

	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%"><tbody>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
				</tbody></table>
			</div>
			<!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": owner}),
		tr(lang, "We wanted to inform you about the status of your invitation to {{.Name}} for your workspace \"{{.Workspace}}\".", map[string]interface{}{"Name": name, "Workspace": workspace}),
		tr(lang, statusKey, data),
		tr(lang, furtherKey, data),
	)
}

func removedFromWorkspaceStatusUpdateToUserPartial(lang, recipientName, workspaceName string) string {
	name := escapeEmailHTML(recipientName)
	workspace := escapeEmailHTML(workspaceName)
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%"><tbody>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
				</tbody></table>
			</div>
			<!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "You have been removed from the workspace \"{{.Workspace}}\" on Bizmate", map[string]interface{}{"Workspace": workspace}),
	)
}

func passwordResetToUserPartial(lang, recipientName, resetLink string) string {
	name := escapeEmailHTML(recipientName)
	link := escapeEmailHTML(resetLink)
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%">
					<tbody>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="center" style="font-size:0px;padding:10px 25px;word-break:break-word;">
							<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="border-collapse:separate;line-height:100%%;"><tbody><tr>
								<td align="center" bgcolor="#007bff" role="presentation" style="border:none;border-radius:3px;cursor:auto;mso-padding-alt:10px 25px;background:#007bff;" valign="middle">
									<a href="%s" style="display:inline-block;background:#007bff;color:white;font-family:Inter, Helvetica, sans-serif;font-size:13px;font-weight:normal;line-height:120%%;margin:0;text-decoration:none;text-transform:none;padding:10px 25px;mso-padding-alt:0px;border-radius:3px;" target="_blank"> %s </a>
								</td></tr></tbody></table>
							</td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:14px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					</tbody>
				</table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "We received a request to reset the password for your Bizmate account.", nil),
		tr(lang, "Click the button below to choose a new password. This link expires in 30 minutes and can be used only once.", nil),
		link,
		tr(lang, "Reset Password", nil),
		tr(lang, "If you did not request a password reset, you can safely ignore this email.", nil),
	)
}

func emailVerificationToUserPartial(lang, recipientName, verifyLink string) string {
	name := escapeEmailHTML(recipientName)
	link := escapeEmailHTML(verifyLink)
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%">
					<tbody>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
						<tr><td align="center" style="font-size:0px;padding:10px 25px;word-break:break-word;">
							<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="border-collapse:separate;line-height:100%%;"><tbody><tr>
								<td align="center" bgcolor="#007bff" role="presentation" style="border:none;border-radius:3px;cursor:auto;mso-padding-alt:10px 25px;background:#007bff;" valign="middle">
									<a href="%s" style="display:inline-block;background:#007bff;color:white;font-family:Inter, Helvetica, sans-serif;font-size:13px;font-weight:normal;line-height:120%%;margin:0;text-decoration:none;text-transform:none;padding:10px 25px;mso-padding-alt:0px;border-radius:3px;" target="_blank"> %s </a>
								</td></tr></tbody></table>
							</td></tr>
						<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:14px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					</tbody>
				</table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "Please verify that this email address belongs to you.", nil),
		tr(lang, "Click the button below to verify your email. This link expires in 24 hours and can be used only once.", nil),
		link,
		tr(lang, "Verify Email", nil),
		tr(lang, "If you did not create a Bizmate account, you can safely ignore this email.", nil),
	)
}

func notificationDigestToUserPartial(lang, recipientName, workspaceName string, items []NotificationDigestItem) string {
	name := escapeEmailHTML(recipientName)
	workspace := escapeEmailHTML(workspaceName)
	itemRows := strings.Builder{}
	for _, item := range items {
		itemRows.WriteString(fmt.Sprintf(`<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1.4;text-align:left;color:#000000;"><a href="%s" style="color:#7c3aed;text-decoration:underline;">%s</a></div></td></tr>`,
			escapeEmailHTML(item.Link),
			escapeEmailHTML(item.Title),
		))
	}
	return fmt.Sprintf(`<!--[if mso | IE]><table align="center" border="0" cellpadding="0" cellspacing="0" class="" role="presentation" style="width:600px;" width="600" bgcolor="#ffffff" ><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->
<div style="background:#ffffff;background-color:#ffffff;margin:0px auto;max-width:600px;">
	<table align="center" border="0" cellpadding="0" cellspacing="0" role="presentation" style="background:#ffffff;background-color:#ffffff;width:100%%;">
		<tbody><tr><td style="direction:ltr;font-size:0px;padding:20px 0;padding-bottom:20px;padding-top:0;text-align:center;">
			<!--[if mso | IE]><table role="presentation" border="0" cellpadding="0" cellspacing="0"><tr><td class="" style="vertical-align:top;width:600px;" ><![endif]-->
			<div class="mj-column-per-100 mj-outlook-group-fix" style="font-size:0px;text-align:left;direction:ltr;display:inline-block;vertical-align:top;width:100%%;">
				<table border="0" cellpadding="0" cellspacing="0" role="presentation" style="vertical-align:top;" width="100%%"><tbody>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					<tr><td align="left" style="font-size:0px;padding:10px 25px;word-break:break-word;"><div style="font-family:Inter, Helvetica, sans-serif;font-size:16px;line-height:1;text-align:left;color:#000000;">%s</div></td></tr>
					%s
				</tbody></table>
			</div><!--[if mso | IE]></td></tr></table><![endif]-->
		</td></tr></tbody>
	</table>
</div>
<!--[if mso | IE]></td></tr></table><![endif]-->`,
		tr(lang, "Hello {{.Name}},", map[string]interface{}{"Name": name}),
		tr(lang, "You have {{.Count}} new notification(s) in \"{{.Workspace}}\" on Bizmate.", map[string]interface{}{"Count": len(items), "Workspace": workspace}),
		itemRows.String(),
	)
}
