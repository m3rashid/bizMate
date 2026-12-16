package invites

import (
	"context"
	netmail "net/mail"
	"net/http"
	"strings"

	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/services/roles"
	"bizMate/utils"

	"github.com/google/uuid"
)

// Create records the invite, makes sure the inviter can grant the Member role,
// and emails the invite link. The email is best-effort.
func Create(ctx context.Context, queries *repository.Queries, workspaceID, inviterID uuid.UUID, email string) (uuid.UUID, error) {
	email = NormalizeEmail(email)
	// the agent tool passes the model's string straight through: a malformed
	// address would create an invite nobody can accept and mail an invalid To
	parsed, err := netmail.ParseAddress(email)
	if err != nil {
		return uuid.Nil, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(ctx, "Invalid email address"))
	}
	email = NormalizeEmail(parsed.Address)
	inviteID, err := utils.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}
	token, err := GenerateToken(inviteID, workspaceID, email)
	if err != nil {
		return uuid.Nil, err
	}

	// acceptance hands out the Member role, so the inviter must be able to
	// grant it: invite-create alone must not become privilege escalation
	if _, err := roles.EnsureMemberRole(ctx, queries, workspaceID, inviterID); err != nil {
		return uuid.Nil, err
	}

	if err := queries.CreateWorkspaceInvite(ctx, repository.CreateWorkspaceInviteParams{
		ID:          inviteID,
		WorkspaceID: workspaceID,
		Email:       email,
		CreatedByID: inviterID,
	}); err != nil {
		return uuid.Nil, err
	}

	go sendInviteEmail(queries, workspaceID, inviterID, email, token)
	return inviteID, nil
}

// Resend re-sends the invitation email for an existing invite with a fresh
// token. The caller has already checked that the invite belongs to the user.
func Resend(ctx context.Context, queries *repository.Queries, invite repository.WorkspaceInvite) error {
	token, err := GenerateToken(invite.ID, invite.WorkspaceID, invite.Email)
	if err != nil {
		return err
	}
	go sendInviteEmail(queries, invite.WorkspaceID, invite.CreatedByID, invite.Email, token)
	return nil
}

func sendInviteEmail(queries *repository.Queries, workspaceID, inviterID uuid.UUID, email, token string) {
	ctx := context.Background()
	inviter, err := queries.GetUserById(ctx, inviterID)
	if err != nil {
		return
	}
	workspace, err := queries.GetWorkspaceById(ctx, workspaceID)
	if err != nil {
		return
	}
	inviteeLang := i18n.English
	// greet by name; an invitee without an account gets the local part, never
	// the full address
	recipientName := strings.SplitN(email, "@", 2)[0]
	if invitee, err := queries.GetUserByEmail(ctx, email); err == nil {
		inviteeLang = invitee.Locale
		if invitee.Name != "" {
			recipientName = invitee.Name
		}
	}
	_ = mailer.Enqueue(ctx, queries, mailer.EmailWorkspaceInvitationRequestToUser(
		inviteeLang,
		email,
		recipientName,
		inviter.Name,
		workspace.Name,
		Link(token),
	))
}
