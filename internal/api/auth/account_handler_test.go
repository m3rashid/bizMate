package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/services/accounts"
	"bizMate/internal/services/twofactor"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// register without a mailer must refuse, not create an account whose verification email can never be sent (MD-153).
func TestRegisterRefusesWithoutAMailer(t *testing.T) {
	env := harness.Require(t)
	email := fmt.Sprintf("signup-%s@t.io", uuid.Must(uuid.NewV7()))

	res := doRequest(t, env.Token, http.MethodPost, "/api/auth/register", map[string]any{
		"name": "Signup User", "email": email, "password": "correct-horse-battery",
	})
	if res.Status != http.StatusServiceUnavailable {
		t.Fatalf("register without a mailer = %d, want 503 (%s)", res.Status, res.Raw)
	}
	if _, err := env.Queries.GetUserByEmail(context.Background(), email); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a refused registration must create no user, got %v", err)
	}
}

// An OAuth account with 2FA must prove it before disabling it; a password field is not proof (MD-159).
func TestOAuthTwoFactorDisableRequiresTheSecondFactor(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	userID := uuid.Must(uuid.NewV7())
	user, err := env.Queries.CreateUser(ctx, repository.CreateUserParams{
		ID: userID, Email: fmt.Sprintf("oauth-%s@t.io", userID), Password: "",
		Name: "OAuth User", Provider: repository.PROVIDER_GOOGLE, EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("create oauth user: %v", err)
	}
	secret, _, err := twofactor.GenerateSecret(user.Email)
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	encrypted, err := twofactor.Encrypt(secret)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	if err := env.Queries.SetUserTwoFactorSecret(ctx, repository.SetUserTwoFactorSecretParams{ID: userID, TwoFactorSecret: &encrypted}); err != nil {
		t.Fatalf("store secret: %v", err)
	}
	if err := env.Queries.EnableUserTwoFactor(ctx, userID); err != nil {
		t.Fatalf("enable 2fa: %v", err)
	}
	sessionID := uuid.Must(uuid.NewV7())
	if err := env.Queries.CreateUserSession(ctx, repository.CreateUserSessionParams{ID: sessionID, UserID: userID, UserAgent: "harness", Ip: "127.0.0.1"}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	token, err := authn.GenerateJWT(userID, user.Email, "", 0, sessionID)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	oauth := harness.Member{User: user, SessionID: sessionID, Token: token}

	wrong := doAs(t, oauth, http.MethodPost, "/api/auth/account/2fa/disable", map[string]any{"password": "000000"})
	if wrong.Status != http.StatusUnauthorized {
		t.Fatalf("disable with a wrong factor = %d, want 401 (%s)", wrong.Status, wrong.Raw)
	}
	if reloaded, err := env.Queries.GetUserById(ctx, userID); err != nil || !reloaded.TwoFactorEnabled {
		t.Fatalf("2fa must stay enabled after a failed proof, enabled = %v (%v)", reloaded.TwoFactorEnabled, err)
	}

	ok := doAs(t, oauth, http.MethodPost, "/api/auth/account/2fa/disable", map[string]any{"password": testTOTP(t, secret)})
	if ok.Status != http.StatusOK {
		t.Fatalf("disable with the current code = %d, want 200 (%s)", ok.Status, ok.Raw)
	}
	if reloaded, err := env.Queries.GetUserById(ctx, userID); err != nil || reloaded.TwoFactorEnabled {
		t.Fatalf("2fa must be disabled after the proof, enabled = %v (%v)", reloaded.TwoFactorEnabled, err)
	}
}

// The 2FA challenge completes only for the account it was minted for and a valid code (MD-158).
func TestTwoFactorLoginNeedsTheCurrentAccountAndCode(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	userID := uuid.Must(uuid.NewV7())
	user, err := env.Queries.CreateUser(ctx, repository.CreateUserParams{
		ID: userID, Email: fmt.Sprintf("2fa-%s@t.io", userID), Password: "x",
		Name: "2FA User", Provider: repository.PROVIDER_CREDENTIALS, EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	secret, _, err := twofactor.GenerateSecret(user.Email)
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	encrypted, err := twofactor.Encrypt(secret)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	if err := env.Queries.SetUserTwoFactorSecret(ctx, repository.SetUserTwoFactorSecretParams{ID: userID, TwoFactorSecret: &encrypted}); err != nil {
		t.Fatalf("store secret: %v", err)
	}
	if err := env.Queries.EnableUserTwoFactor(ctx, userID); err != nil {
		t.Fatalf("enable 2fa: %v", err)
	}
	user, err = env.Queries.GetUserById(ctx, userID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	challenge, err := generateTwoFactorChallenge(user)
	if err != nil {
		t.Fatalf("challenge: %v", err)
	}
	code := testTOTP(t, secret)

	if ok := doRequest(t, env.Token, http.MethodPost, "/api/auth/login/2fa", map[string]any{"challenge": challenge, "code": code}); ok.Status != http.StatusOK {
		t.Fatalf("valid 2fa login = %d, want 200 (%s)", ok.Status, ok.Raw)
	}
	if wrong := doRequest(t, env.Token, http.MethodPost, "/api/auth/login/2fa", map[string]any{"challenge": challenge, "code": "000000"}); wrong.Status != http.StatusUnauthorized {
		t.Fatalf("wrong 2fa code = %d, want 401 (%s)", wrong.Status, wrong.Raw)
	}

	// a challenge minted for the old address must die when the email changes
	if _, err := env.Pool.Exec(ctx, "update users set email = $1 where id = $2", fmt.Sprintf("moved-%s@t.io", userID), userID); err != nil {
		t.Fatalf("change email: %v", err)
	}
	if stale := doRequest(t, env.Token, http.MethodPost, "/api/auth/login/2fa", map[string]any{"challenge": challenge, "code": code}); stale.Status != http.StatusUnauthorized {
		t.Fatalf("challenge for the old email = %d, want 401 (%s)", stale.Status, stale.Raw)
	}
}

// Regenerating recovery codes must atomically replace the old set: a leaked old code can never work again (MD-217).
func TestRegeneratingRecoveryCodesInvalidatesTheOldOnes(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	password := "regen-password-123"
	hashed, err := accounts.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	userID := uuid.Must(uuid.NewV7())
	user, err := env.Queries.CreateUser(ctx, repository.CreateUserParams{
		ID: userID, Email: fmt.Sprintf("regen-%s@t.io", userID), Password: hashed,
		Name: "Regen User", Provider: repository.PROVIDER_CREDENTIALS, EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	secret, _, err := twofactor.GenerateSecret(user.Email)
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	encrypted, err := twofactor.Encrypt(secret)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	if err := env.Queries.SetUserTwoFactorSecret(ctx, repository.SetUserTwoFactorSecretParams{ID: userID, TwoFactorSecret: &encrypted}); err != nil {
		t.Fatalf("store secret: %v", err)
	}
	if err := env.Queries.EnableUserTwoFactor(ctx, userID); err != nil {
		t.Fatalf("enable 2fa: %v", err)
	}
	oldCodes, err := rotateRecoveryCodes(ctx, env.Queries, userID, false)
	if err != nil {
		t.Fatalf("seed codes: %v", err)
	}
	sessionID := uuid.Must(uuid.NewV7())
	if err := env.Queries.CreateUserSession(ctx, repository.CreateUserSessionParams{ID: sessionID, UserID: userID, UserAgent: "harness", Ip: "127.0.0.1"}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	token, err := authn.GenerateJWT(userID, user.Email, user.Avatar, user.TokenVersion, sessionID)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	member := harness.Member{User: user, SessionID: sessionID, Token: token}

	res := doAs(t, member, http.MethodPost, "/api/auth/account/2fa/recovery-codes", map[string]any{"password": password})
	if res.Status != http.StatusOK {
		t.Fatalf("regenerate = %d, want 200 (%s)", res.Status, res.Raw)
	}
	newCodes := []string{}
	for _, raw := range res.Data().(map[string]any)["recoveryCodes"].([]any) {
		newCodes = append(newCodes, raw.(string))
	}
	if len(newCodes) != 8 {
		t.Fatalf("regenerated %d codes, want 8", len(newCodes))
	}
	for _, code := range oldCodes {
		rows, err := env.Queries.ConsumeRecoveryCode(ctx, repository.ConsumeRecoveryCodeParams{UserID: userID, CodeHash: twofactor.HashRecoveryCode(code)})
		if err != nil || rows != 0 {
			t.Fatalf("an old recovery code must be gone, rows = %d (%v)", rows, err)
		}
	}
	rows, err := env.Queries.ConsumeRecoveryCode(ctx, repository.ConsumeRecoveryCodeParams{UserID: userID, CodeHash: twofactor.HashRecoveryCode(newCodes[0])})
	if err != nil || rows != 1 {
		t.Fatalf("a new recovery code must work, rows = %d (%v)", rows, err)
	}

	account := doAs(t, member, http.MethodGet, "/api/auth/account", nil)
	if remaining := account.Data().(map[string]any)["recoveryCodesRemaining"]; remaining != float64(7) {
		t.Fatalf("remaining recovery codes = %v, want 7", remaining)
	}
}

func TestUnverifiedUserCannotAcceptAnInvite(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	inviteEmail := fmt.Sprintf("%s@t.io", uuid.Must(uuid.NewV7()))
	inviteID := uuid.Must(uuid.NewV7())
	if err := env.Queries.CreateWorkspaceInvite(ctx, repository.CreateWorkspaceInviteParams{
		ID: inviteID, WorkspaceID: env.Workspace.ID, Email: inviteEmail, CreatedByID: env.User.ID,
	}); err != nil {
		t.Fatalf("create invite: %v", err)
	}

	userID := uuid.Must(uuid.NewV7())
	user, err := env.Queries.CreateUser(ctx, repository.CreateUserParams{
		ID: userID, Email: inviteEmail, Password: "x", Name: "Unverified User",
		Provider: repository.PROVIDER_CREDENTIALS, EmailVerified: false,
	})
	if err != nil {
		t.Fatalf("create unverified user: %v", err)
	}
	sessionID := uuid.Must(uuid.NewV7())
	if err := env.Queries.CreateUserSession(ctx, repository.CreateUserSessionParams{ID: sessionID, UserID: userID, UserAgent: "harness", Ip: "127.0.0.1"}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	token, err := authn.GenerateJWT(userID, inviteEmail, "", 0, sessionID)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	unverified := harness.Member{User: user, SessionID: sessionID, Token: token}

	res := doRequest(t, unverified.Token, http.MethodPost, "/api/auth/invites/respond", map[string]any{
		"inviteId": inviteID, "accepted": true, "token": "not-a-real-token",
	})
	if res.Status != http.StatusForbidden {
		t.Fatalf("unverified accept = %d, want 403 (%s)", res.Status, res.Raw)
	}
	if _, err := env.Queries.GetInviteById(ctx, inviteID); err != nil {
		t.Fatalf("the invite must survive a refused acceptance: %v", err)
	}
	if member, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{UserID: userID, WorkspaceID: env.Workspace.ID}); err != nil || member {
		t.Fatalf("an unverified user must not join the workspace, member = %v (%v)", member, err)
	}
}
