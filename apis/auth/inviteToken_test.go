package auth

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func setInviteTokenTestEnv() {
	utils.Env = utils.Environment{
		SessionSecret: "0123456789abcdef0123456789abcdef",
		FrontendUrl:   "http://localhost:3000",
	}
}

func testInvite(email string) repository.WorkspaceInvite {
	return repository.WorkspaceInvite{
		ID:          uuid.New(),
		WorkspaceID: uuid.New(),
		Email:       email,
	}
}

func TestWorkspaceInviteTokenBindsToTheInvite(t *testing.T) {
	setInviteTokenTestEnv()
	invite := testInvite("alice@company.com")

	token, err := generateWorkspaceInviteToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkspaceInviteToken(token, invite); err != nil {
		t.Fatalf("token for its own invite must verify: %v", err)
	}

	if err := verifyWorkspaceInviteToken("", invite); err == nil {
		t.Fatal("a matching email address without the emailed token must not accept the invite")
	}

	other := testInvite("bob@company.com")
	otherToken, err := generateWorkspaceInviteToken(other.ID, other.WorkspaceID, other.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkspaceInviteToken(otherToken, invite); err == nil {
		t.Fatal("a token for another invite must not accept this invite")
	}

	// same invite id, different addressed email: still not proof for this invite
	foreignEmailToken, err := SignWorkspaceInviteToken(invite.ID, invite.WorkspaceID, "mallory@evil.com", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkspaceInviteToken(foreignEmailToken, invite); err == nil {
		t.Fatal("a token addressed to another email must not accept this invite")
	}
}

func TestWorkspaceInviteTokenRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	setInviteTokenTestEnv()
	invite := testInvite("alice@company.com")

	expired, err := SignWorkspaceInviteToken(invite.ID, invite.WorkspaceID, invite.Email, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkspaceInviteToken(expired, invite); err == nil {
		t.Fatal("an expired invite token must not accept the invite")
	}

	token, err := generateWorkspaceInviteToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		t.Fatal(err)
	}
	// flip a char early in the signature: changing the last one can only touch
	// base64 padding bits and leave the decoded signature intact
	sigIndex := strings.LastIndex(token, ".") + 2
	replacement := "A"
	if token[sigIndex] == 'A' {
		replacement = "B"
	}
	tampered := token[:sigIndex] + replacement + token[sigIndex+1:]
	if err := verifyWorkspaceInviteToken(tampered, invite); err == nil {
		t.Fatal("a tampered invite token must not accept the invite")
	}

	sessionToken, err := utils.GenerateJWT(uuid.New(), invite.Email, "", 0, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkspaceInviteToken(sessionToken, invite); err == nil {
		t.Fatal("a session JWT must not be usable as an invite token")
	}

	noneToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, workspaceInviteTokenClaims{
		Purpose:     workspaceInviteTokenPurpose,
		InviteID:    invite.ID,
		WorkspaceID: invite.WorkspaceID,
		Email:       invite.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    workspaceInviteTokenIssuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkspaceInviteToken(noneToken, invite); err == nil {
		t.Fatal("an unsigned invite token must not accept the invite")
	}

	utils.Env.SessionSecret = "ffffffffffffffffffffffffffffffff"
	if err := verifyWorkspaceInviteToken(token, invite); err == nil {
		t.Fatal("a token signed with another secret must not accept the invite")
	}
}

func TestWorkspaceInviteLinkCarriesTheToken(t *testing.T) {
	setInviteTokenTestEnv()
	invite := testInvite("alice@company.com")
	token, err := generateWorkspaceInviteToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		t.Fatal(err)
	}

	link := workspaceInviteLink(token)
	if !strings.HasPrefix(link, "http://localhost:3000/app?inviteToken=") || !strings.Contains(link, token) {
		t.Fatalf("invitation link does not carry the signed token: %s", link)
	}
}

func TestAcceptingAnInviteWithoutTheEmailedTokenIsRejected(t *testing.T) {
	setInviteTokenTestEnv()
	app := fiber.New()
	app.Post("/invites/respond", func(ctx *fiber.Ctx) error {
		ctx.Locals("userId", uuid.New())
		ctx.Locals("email", "alice@company.com")
		return ctx.Next()
	}, acceptOrRejectWorkspaceInvite)

	body := fmt.Sprintf(`{"inviteId":%q,"accepted":true}`, uuid.New())
	req := httptest.NewRequest(fiber.MethodPost, "/invites/respond", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("accepting without an invite token: got %d, want 400", resp.StatusCode)
	}
}
