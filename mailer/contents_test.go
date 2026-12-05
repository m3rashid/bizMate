package mailer

import (
	"strings"
	"testing"
)

func TestEmailTemplatesEscapeUserControlledHTML(t *testing.T) {
	body := rolesUpdateToUserPartial(`<img src=x onerror=alert(1)>`, `Workspace "><a href=bad>`, []string{`<script>x</script>`})
	for _, raw := range []string{"<img src=", "<a href=bad>", "<script>"} {
		if strings.Contains(body, raw) {
			t.Fatalf("email contains unescaped HTML %q: %s", raw, body)
		}
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("escaped user text should remain readable")
	}

	invite := workspaceInvitationRequestToUserPartial("user", "owner", "workspace", `https://app.example/" onclick="alert(1)`)
	if strings.Contains(invite, `href="https://app.example/" onclick=`) {
		t.Fatal("invitation link escaped its href attribute")
	}
}

func TestPasswordResetEmailContainsTheResetLink(t *testing.T) {
	link := "https://app.example/auth/reset-password?token=abc.def"
	email := EmailPasswordResetToUser("alice@company.com", "Alice", link)
	if len(email.To) != 1 || email.To[0] != "alice@company.com" {
		t.Fatalf("reset email recipients = %v", email.To)
	}
	if !strings.Contains(email.BodyHtml, link) {
		t.Fatal("reset email does not contain the reset link")
	}
}
