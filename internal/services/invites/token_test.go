package invites

import (
	"strings"
	"testing"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func setInviteTokenTestEnv() {
	env.Env = env.Environment{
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

	token, err := GenerateToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken(token, invite); err != nil {
		t.Fatalf("token for its own invite must verify: %v", err)
	}

	if err := VerifyToken("", invite); err == nil {
		t.Fatal("a matching email address without the emailed token must not accept the invite")
	}

	other := testInvite("bob@company.com")
	otherToken, err := GenerateToken(other.ID, other.WorkspaceID, other.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken(otherToken, invite); err == nil {
		t.Fatal("a token for another invite must not accept this invite")
	}

	// same invite id, different addressed email: still not proof for this invite
	foreignEmailToken, err := SignToken(invite.ID, invite.WorkspaceID, "mallory@evil.com", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken(foreignEmailToken, invite); err == nil {
		t.Fatal("a token addressed to another email must not accept this invite")
	}
}

func TestWorkspaceInviteTokenRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	setInviteTokenTestEnv()
	invite := testInvite("alice@company.com")

	expired, err := SignToken(invite.ID, invite.WorkspaceID, invite.Email, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken(expired, invite); err == nil {
		t.Fatal("an expired invite token must not accept the invite")
	}

	token, err := GenerateToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		t.Fatal(err)
	}
	// flip an early signature char: changing the last one may only touch base64 padding bits
	sigIndex := strings.LastIndex(token, ".") + 2
	replacement := "A"
	if token[sigIndex] == 'A' {
		replacement = "B"
	}
	tampered := token[:sigIndex] + replacement + token[sigIndex+1:]
	if err := VerifyToken(tampered, invite); err == nil {
		t.Fatal("a tampered invite token must not accept the invite")
	}

	sessionToken, err := authn.GenerateJWT(uuid.New(), invite.Email, "", 0, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken(sessionToken, invite); err == nil {
		t.Fatal("a session JWT must not be usable as an invite token")
	}

	noneToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, TokenClaims{
		Purpose:     TokenPurpose,
		InviteID:    invite.ID,
		WorkspaceID: invite.WorkspaceID,
		Email:       invite.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken(noneToken, invite); err == nil {
		t.Fatal("an unsigned invite token must not accept the invite")
	}

	env.Env.SessionSecret = "ffffffffffffffffffffffffffffffff"
	if err := VerifyToken(token, invite); err == nil {
		t.Fatal("a token signed with another secret must not accept the invite")
	}
}

func TestWorkspaceInviteLinkCarriesTheToken(t *testing.T) {
	setInviteTokenTestEnv()
	invite := testInvite("alice@company.com")
	token, err := GenerateToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		t.Fatal(err)
	}

	link := Link(token)
	if !strings.HasPrefix(link, "http://localhost:3000/app?inviteToken=") || !strings.Contains(link, token) {
		t.Fatalf("invitation link does not carry the signed token: %s", link)
	}
}
