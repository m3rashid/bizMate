package invites

import (
	"context"
	"errors"
	"net/http"
	netmail "net/mail"
	"strings"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/mailer"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/roles"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Create records the invite, checks the inviter can grant Member, and emails the link (best-effort).
func Create(ctx context.Context, queries *repository.Queries, workspaceID, inviterID uuid.UUID, email string) (uuid.UUID, error) {
	email = shared.NormalizeEmail(email)
	// the agent tool passes the model's string through: a malformed address means an unclaimable invite and invalid To
	parsed, err := netmail.ParseAddress(email)
	if err != nil {
		return uuid.Nil, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(ctx, "Invalid email address"))
	}
	email = shared.NormalizeEmail(parsed.Address)
	inviteID, err := shared.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}
	token, err := GenerateToken(inviteID, workspaceID, email)
	if err != nil {
		return uuid.Nil, err
	}

	// acceptance hands out Member, so the inviter must be able to grant it: invite-create must not escalate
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

// Resend re-sends the invite email with a fresh token; the caller already checked the invite belongs to the user.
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
	// greet by name; an invitee without an account gets the local part, never the full address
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

var (
	ErrInviteNotFound         = errors.New("invite not found")
	ErrInviteEmailMismatch    = errors.New("invite belongs to another email")
	ErrInviteTokenInvalid     = errors.New("invite token invalid or expired")
	ErrInviteeEmailUnverified = errors.New("invitee email is not verified")
	ErrInviteRoleNotGrantable = errors.New("invite role cannot be granted")
)

const (
	acceptInviteCode = "accept_workspace_invite"
	rejectInviteCode = "reject_workspace_invite"
)

// AcceptOrReject consumes an invite for the signed-in user. Accepting also joins the workspace,
// assigns the default member role and emits the invite-accepted/user-joined workflow triggers.
func AcceptOrReject(ctx context.Context, queries *repository.Queries, userID, inviteID uuid.UUID, token string, accepted bool) error {
	user, err := queries.GetUserById(ctx, userID)
	if err != nil {
		return err
	}
	// login already requires a verified address; the invite path re-checks so an unverified account can never consume one.
	if !user.EmailVerified {
		return ErrInviteeEmailUnverified
	}

	if !accepted {
		invite, err := queries.GetInviteById(ctx, inviteID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteNotFound
		}
		if err != nil {
			return err
		}
		// only the invited email may consume an invite
		if !strings.EqualFold(invite.Email, user.Email) {
			return ErrInviteEmailMismatch
		}
		rows, err := queries.DeleteWorkspaceInvite(ctx, repository.DeleteWorkspaceInviteParams{ID: inviteID, WorkspaceID: invite.WorkspaceID})
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrInviteNotFound
		}
		go jobs.LogInfo(rejectInviteCode, user.Email, uuid.Nil, repository.WorkspaceInviteObjectType, repository.LogData{"invite_id": inviteID.String(), "email": user.Email})
		go sendInviteStatusUpdateToCreator(queries, invite, user.Name, false)
		return nil
	}

	var invite repository.WorkspaceInvite
	if err := queries.WithinTx(ctx, func(tx *repository.Queries) error {
		var err error
		invite, err = tx.GetInviteById(ctx, inviteID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteNotFound
		}
		if err != nil {
			return err
		}

		// single-use, addressed to one email: invites are consumed by deletion, so no status check is needed
		if !strings.EqualFold(invite.Email, user.Email) {
			return ErrInviteEmailMismatch
		}
		if err := VerifyToken(token, invite); err != nil {
			return ErrInviteTokenInvalid
		}

		if err := tx.AddUserToWorkspace(ctx, repository.AddUserToWorkspaceParams{UserID: userID, WorkspaceID: invite.WorkspaceID}); err != nil {
			return err
		}
		// accepting an invite must also grant a role, or the new member lands in the workspace with no permissions.
		if err := roles.AssignDefaultMemberRole(ctx, tx, invite, userID); err != nil {
			if errors.Is(err, roles.ErrInviteRoleNotGrantable) {
				return ErrInviteRoleNotGrantable
			}
			return err
		}

		rows, err := tx.DeleteWorkspaceInvite(ctx, repository.DeleteWorkspaceInviteParams{ID: inviteID, WorkspaceID: invite.WorkspaceID})
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrInviteNotFound
		}
		return nil
	}); err != nil {
		return err
	}

	go jobs.LogInfo(acceptInviteCode, user.Email, uuid.Nil, repository.WorkspaceInviteObjectType, repository.LogData{"invite_id": inviteID.String()})
	go sendInviteStatusUpdateToCreator(queries, invite, user.Name, true)
	go workflow.Dispatch(context.Background(), invite.WorkspaceID, workflow.TriggerInviteAccepted, model.WorkflowTriggerConfig{
		"invite_id":     invite.ID.String(),
		"email":         user.Email,
		"user_id":       user.ID.String(),
		"invited_by_id": invite.CreatedByID.String(),
		"workspace_id":  invite.WorkspaceID.String(),
	}, "invite_accepted:"+invite.ID.String())
	go workflow.Dispatch(context.Background(), invite.WorkspaceID, workflow.TriggerUserJoined, model.WorkflowTriggerConfig{
		"user_id":      user.ID.String(),
		"email":        user.Email,
		"name":         user.Name,
		"workspace_id": invite.WorkspaceID.String(),
	}, "user_joined:"+invite.ID.String())
	return nil
}

// sendInviteStatusUpdateToCreator notifies the creator of accept/reject; best-effort, failures are logged, never fatal.
func sendInviteStatusUpdateToCreator(queries *repository.Queries, invite repository.WorkspaceInvite, inviteeName string, accepted bool) {
	ctx := context.Background()
	creator, err := queries.GetUserById(ctx, invite.CreatedByID)
	if err != nil {
		jobs.LogError(acceptInviteCode, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
		return
	}
	workspace, err := queries.GetWorkspaceById(ctx, invite.WorkspaceID)
	if err != nil {
		jobs.LogError(acceptInviteCode, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
		return
	}
	if err := mailer.Enqueue(ctx, queries, mailer.EmailWorkspaceInvitationStatusUpdateToAdmin(
		creator.Locale, creator.Email, inviteeName, creator.Name, workspace.Name, accepted,
	)); err != nil {
		jobs.LogError(acceptInviteCode, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
	}
}
