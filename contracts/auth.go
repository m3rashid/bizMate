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

// WorkspaceUser is one member row of the workspace user list: the member's
// account fields plus the role they hold in the workspace.
type WorkspaceUser struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Avatar      string    `json:"avatar"`
	Deactivated *bool     `json:"deactivated"`
	CreatedAt   time.Time `json:"created_at"`
	Provider    string    `json:"provider"`
	RoleID      *string   `json:"role_id"`
	RoleName    *string   `json:"role_name"`
}

func WorkspaceUserFromRow(row repository.PaginateUsersInWorkspaceRow) WorkspaceUser {
	return WorkspaceUser{
		ID:          row.ID,
		Name:        row.Name,
		Email:       row.Email,
		Phone:       row.Phone,
		Avatar:      row.Avatar,
		Deactivated: row.Deactivated,
		CreatedAt:   row.CreatedAt.Time,
		Provider:    row.Provider,
		RoleID:      optionalUUID(row.RoleID),
		RoleName:    row.RoleName,
	}
}

func WorkspaceUsersFromRows(rows []repository.PaginateUsersInWorkspaceRow) []WorkspaceUser {
	out := make([]WorkspaceUser, 0, len(rows))
	for _, row := range rows {
		out = append(out, WorkspaceUserFromRow(row))
	}
	return out
}

// WorkspaceMember is one workspace member as pickers see it: id and display
// name only, so emails stay private.
type WorkspaceMember struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// WorkspaceMembersFromRows keeps a nil list nil so the JSON payload is
// unchanged (null stays null, a list stays a list).
func WorkspaceMembersFromRows(rows []repository.ListWorkspaceMembersRow) []WorkspaceMember {
	if rows == nil {
		return nil
	}
	out := make([]WorkspaceMember, 0, len(rows))
	for _, row := range rows {
		out = append(out, WorkspaceMember{ID: row.ID, Name: row.Name})
	}
	return out
}

// AuthSession is the check-auth answer: the signed-in user and a bearer token.
type AuthSession struct {
	User  PartialUser `json:"user"`
	Token string      `json:"token"`
}

// TwoFactorChallenge is the login answer when a second factor is required.
type TwoFactorChallenge struct {
	TwoFactorRequired bool   `json:"twoFactorRequired"`
	Challenge         string `json:"challenge"`
}

// TwoFactorSetup is the secret and otpauth URI shown while enrolling.
type TwoFactorSetup struct {
	Secret     string `json:"secret"`
	OtpauthUri string `json:"otpauthUri"`
}

// RecoveryCodes are the one-time codes returned when 2FA is enabled or
// regenerated.
type RecoveryCodes struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

// OAuthRedirect is the consent decision answer: where the browser goes next.
type OAuthRedirect struct {
	RedirectTo string `json:"redirect_to"`
}

// OAuthConsentClient is the client asking for access on the consent page.
type OAuthConsentClient struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Origin string    `json:"origin"`
}

// OAuthConsentWorkspace is one workspace the user can grant the client in.
type OAuthConsentWorkspace struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Scopes []string  `json:"scopes"`
}

// OAuthConsent is the authorization request the consent page renders.
type OAuthConsent struct {
	Client      OAuthConsentClient      `json:"client"`
	RedirectURI string                  `json:"redirect_uri"`
	Scopes      []string                `json:"scopes"`
	State       string                  `json:"state"`
	Resource    string                  `json:"resource"`
	Workspaces  []OAuthConsentWorkspace `json:"workspaces"`
}

// RegisterBodyReq is the sign-up request.
type RegisterBodyReq struct {
	Name     string `json:"name" validate:"required,min=3,max=50"`
	Email    string `json:"email" validate:"required,email,min=5,max=254"`
	Phone    string `json:"phone,omitempty"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

// LoginBodyReq is the password login request.
type LoginBodyReq struct {
	Email    string `json:"email" validate:"required,email,min=3,max=254"`
	Password string `json:"password" validate:"required"`
}

// ForgotPasswordReq asks for a password reset link.
type ForgotPasswordReq struct {
	Email string `json:"email" validate:"required,email,min=5,max=254"`
}

// ResetPasswordReq sets a new password with a reset token.
type ResetPasswordReq struct {
	Token    string `json:"token"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

// VerifyEmailReq proves an email address with a token.
type VerifyEmailReq struct {
	Token string `json:"token"`
}

// ResendVerificationReq asks for a new verification email.
type ResendVerificationReq struct {
	Email string `json:"email" validate:"required,email,min=5,max=254"`
}

// CreateWorkspaceReq is the request to create a workspace.
type CreateWorkspaceReq struct {
	Name        string `json:"name" validate:"required,min=3,max=50"`
	Color       string `json:"color" validate:"required"`
	Description string `json:"description" validate:"max=500"`
}

// AcceptOrRejectWorkspaceInviteReq answers a workspace invite. Token is only
// required when accepting: it proves ownership of the invited email.
type AcceptOrRejectWorkspaceInviteReq struct {
	InviteID uuid.UUID `json:"inviteId" validate:"required"`
	Accepted *bool     `json:"accepted" validate:"required"`
	Token    string    `json:"token"`
}

// SendWorkspaceInviteReq invites an email to the workspace.
type SendWorkspaceInviteReq struct {
	Email string `json:"email" validate:"required,email"`
}

// ResendWorkspaceInviteReq re-sends the invitation email for a pending invite
// addressed to the signed-in user.
type ResendWorkspaceInviteReq struct {
	InviteID uuid.UUID `json:"inviteId" validate:"required"`
}

// RevokeWorkspaceInviteReq revokes a pending workspace invite.
type RevokeWorkspaceInviteReq struct {
	InviteID uuid.UUID `json:"inviteId" validate:"required"`
}

// RemoveUserFromWorkspaceReqBody removes a member from the workspace.
type RemoveUserFromWorkspaceReqBody struct {
	UserID uuid.UUID `json:"userId" validate:"required"`
}

// UpdateWorkspaceReq is the request to edit a workspace.
type UpdateWorkspaceReq struct {
	Name        string `json:"name" validate:"required,min=3,max=50"`
	Color       string `json:"color" validate:"required"`
	Description string `json:"description" validate:"max=500"`
}

// TransferWorkspaceOwnershipReq hands the workspace to another member.
type TransferWorkspaceOwnershipReq struct {
	UserID uuid.UUID `json:"userId" validate:"required"`
}

// DeleteWorkspaceReq deletes a workspace; the password is rechecked.
type DeleteWorkspaceReq struct {
	Password string `json:"password"`
}

// UpdateAccountProfileReq edits the signed-in user's profile.
type UpdateAccountProfileReq struct {
	Name   string `json:"name" validate:"required,min=1,max=50"`
	Phone  string `json:"phone" validate:"max=15"`
	Avatar string `json:"avatar" validate:"max=500"`
	Locale string `json:"locale" validate:"required,oneof=en hi ur"`
}

// ChangePasswordReq changes the password after proving the current one.
type ChangePasswordReq struct {
	CurrentPassword string `json:"currentPassword" validate:"required,min=8,max=72"`
	NewPassword     string `json:"newPassword" validate:"required,min=8,max=72"`
}

// ChangeEmailReq changes the account email after proving the password.
type ChangeEmailReq struct {
	Email    string `json:"email" validate:"required,email,min=5,max=254"`
	Password string `json:"password" validate:"required"`
}

// DeleteAccountReq deletes the account; the password is rechecked.
type DeleteAccountReq struct {
	Password string `json:"password"`
}

// RevokeSessionReq revokes one signed-in session.
type RevokeSessionReq struct {
	SessionId uuid.UUID `json:"sessionId" validate:"required"`
}

// TwoFactorPasswordReq rechecks the password for a 2FA change.
type TwoFactorPasswordReq struct {
	Password string `json:"password"`
}

// TwoFactorCodeReq confirms a change with a 2FA code.
type TwoFactorCodeReq struct {
	Code string `json:"code" validate:"required"`
}

// TwoFactorLoginReq completes a login with a second factor.
type TwoFactorLoginReq struct {
	Challenge string `json:"challenge" validate:"required"`
	Code      string `json:"code" validate:"required"`
	// skip the code on this browser for 30 days
	RememberDevice bool `json:"rememberDevice"`
}

// DeletePasskeyReq removes one registered passkey.
type DeletePasskeyReq struct {
	ID       uuid.UUID `json:"id" validate:"required"`
	Password string    `json:"password"`
}

// TwoFactorChallengeReq names a pending 2FA login challenge.
type TwoFactorChallengeReq struct {
	Challenge string `json:"challenge" validate:"required"`
}
