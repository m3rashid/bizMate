package invites

import (
	"context"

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
	if invitee, err := queries.GetUserByEmail(ctx, email); err == nil {
		inviteeLang = invitee.Locale
	}
	_ = mailer.Enqueue(ctx, queries, mailer.EmailWorkspaceInvitationRequestToUser(
		inviteeLang,
		email,
		inviter.Name,
		workspace.Name,
		Link(token),
	))
}
