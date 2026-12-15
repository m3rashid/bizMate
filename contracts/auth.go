package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// PartialUser is the public user payload returned by the auth endpoints.
type PartialUser struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Avatar    string    `json:"avatar"`
	CreatedAt time.Time `json:"createdAt"`
}

func PartialUserFromModel(user repository.User) PartialUser {
	return PartialUser{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		Avatar:    user.Avatar,
		CreatedAt: user.CreatedAt.Time,
	}
}

// AccountUser is the signed-in user's account settings payload.
type AccountUser struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	Phone            string    `json:"phone"`
	Avatar           string    `json:"avatar"`
	Locale           string    `json:"locale"`
	Provider         string    `json:"provider"`
	TwoFactorEnabled bool      `json:"twoFactorEnabled"`
	// remaining unused recovery codes; zero when 2FA is off
	RecoveryCodesRemaining int64 `json:"recoveryCodesRemaining"`
	PasskeysEnabled        bool  `json:"passkeysEnabled"`
}

// AccountSession is one device entry of the account session list.
type AccountSession struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"userAgent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Current    bool      `json:"current"`
}

// AccountPasskey is one registered passkey.
type AccountPasskey struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// Workspace mirrors the workspace row returned by the workspace endpoints.
type Workspace struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Deleted     *bool     `json:"deleted"`
	Color       string    `json:"color"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedByID uuid.UUID `json:"created_by_id"`
}

func WorkspaceFromModel(workspace repository.Workspace) Workspace {
	return Workspace{
		ID:          workspace.ID,
		Name:        workspace.Name,
		Description: workspace.Description,
		Deleted:     workspace.Deleted,
		Color:       workspace.Color,
		CreatedAt:   workspace.CreatedAt.Time,
		CreatedByID: workspace.CreatedByID,
	}
}

func WorkspacesFromModels(workspaces []repository.Workspace) []Workspace {
	out := make([]Workspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		out = append(out, WorkspaceFromModel(workspace))
	}
	return out
}

// WorkspaceInviteRecord is one invitation as the workspace admin sees it.
type WorkspaceInviteRecord struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Email       string    `json:"email"`
	Status      int32     `json:"status"`
	CreatedByID uuid.UUID `json:"created_by_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func WorkspaceInviteRecordFromModel(invite repository.WorkspaceInvite) WorkspaceInviteRecord {
	return WorkspaceInviteRecord{
		ID:          invite.ID,
		WorkspaceID: invite.WorkspaceID,
		Email:       invite.Email,
		Status:      invite.Status,
		CreatedByID: invite.CreatedByID,
		CreatedAt:   invite.CreatedAt.Time,
	}
}

// WorkspaceInvite is one pending invitation as the invited user sees it.
type WorkspaceInvite struct {
	InviteID      uuid.UUID `json:"invite_id"`
	WorkspaceID   uuid.UUID `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	Email         string    `json:"email"`
	Status        int32     `json:"status"`
	CreatedByID   uuid.UUID `json:"created_by_id"`
}

func WorkspaceInviteFromRow(row repository.GetWorkspaceInviteByEmailRow) WorkspaceInvite {
	return WorkspaceInvite{
		InviteID:      row.InviteID,
		WorkspaceID:   row.WorkspaceID,
		WorkspaceName: row.WorkspaceName,
		Email:         row.Email,
		Status:        row.Status,
		CreatedByID:   row.CreatedByID,
	}
}
