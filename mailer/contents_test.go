package mailer

import (
	"strings"
	"testing"
)

func TestEmailTemplatesEscapeUserControlledHTML(t *testing.T) {
	body := rolesUpdateToUserPartial("en", `<img src=x onerror=alert(1)>`, `Workspace "><a href=bad>`, []string{`<script>x</script>`})
	for _, raw := range []string{"<img src=", "<a href=bad>", "<script>"} {
		if strings.Contains(body, raw) {
			t.Fatalf("email contains unescaped HTML %q: %s", raw, body)
		}
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("escaped user text should remain readable")
	}

	invite := workspaceInvitationRequestToUserPartial("en", "user", "owner", "workspace", `https://app.example/" onclick="alert(1)`)
	if strings.Contains(invite, `href="https://app.example/" onclick=`) {
		t.Fatal("invitation link escaped its href attribute")
	}
}

func TestPasswordResetEmailContainsTheResetLink(t *testing.T) {
	link := "https://app.example/auth/reset-password?token=abc.def"
	email := EmailPasswordResetToUser("en", "alice@company.com", "Alice", link)
	if len(email.To) != 1 || email.To[0] != "alice@company.com" {
		t.Fatalf("reset email recipients = %v", email.To)
	}
	if !strings.Contains(email.BodyHtml, link) {
		t.Fatal("reset email does not contain the reset link")
	}
}

func TestVerificationEmailContainsTheVerificationLink(t *testing.T) {
	link := "https://app.example/auth/verify-email?token=abc.def"
	email := EmailVerifyEmailToUser("en", "alice@company.com", "Alice", link)
	if len(email.To) != 1 || email.To[0] != "alice@company.com" {
		t.Fatalf("verification email recipients = %v", email.To)
	}
	if !strings.Contains(email.BodyHtml, link) {
		t.Fatal("verification email does not contain the verification link")
	}
}

func TestEmailsUseRecipientLanguage(t *testing.T) {
	email := EmailPasswordResetToUser("hi", "alice@company.com", "Alice", "https://app.example/reset")
	if email.Subject != "अपना Bizmate पासवर्ड रीसेट करें" {
		t.Fatalf("subject = %q", email.Subject)
	}
	if !strings.Contains(email.BodyHtml, "नया पासवर्ड चुनने के लिए") {
		t.Fatal("email body was not localized")
	}
}

func TestNotificationDigestBatchesAndEscapesItems(t *testing.T) {
	email := NotificationDigestToUser("en", "alice@company.com", "Alice", "Acme", []NotificationDigestItem{
		{Title: "New response to Contact us", Link: "https://app.example/app/ws/forms/f/responses"},
		{Title: `<script>alert(1)</script>`, Link: `https://app.example/" onclick="alert(1)`},
	})
	if len(email.To) != 1 || email.To[0] != "alice@company.com" {
		t.Fatalf("digest recipients = %v", email.To)
	}
	if !strings.Contains(email.BodyHtml, "You have 2 new notification(s)") {
		t.Fatal("digest does not batch both notifications")
	}
	if strings.Contains(email.BodyHtml, "<script>") || strings.Contains(email.BodyHtml, `href="https://app.example/" onclick=`) {
		t.Fatal("digest contains unescaped user-controlled HTML")
	}
}
