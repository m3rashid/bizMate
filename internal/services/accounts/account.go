package accounts

import (
	"context"
	"errors"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	oauthdomain "bizMate/internal/services/oauth"

	"github.com/google/uuid"
)

var (
	ErrUserNotFound    = errors.New("user not found")
	ErrWrongPassword   = errors.New("password is incorrect")
	ErrNoPassword      = errors.New("this account does not use a password")
	ErrEmailInUse      = errors.New("email address is already in use")
	ErrPasswordChanged = errors.New("password changed meanwhile")
	ErrSameEmail       = errors.New("already this email address")
	ErrOwnsWorkspaces  = errors.New("user still owns workspaces")
	ErrSessionNotFound = errors.New("session not found")
	ErrCurrentPassword = errors.New("current password is incorrect")
)

// UpdateProfile writes the editable account fields and returns the stored user.
func UpdateProfile(ctx context.Context, queries *repository.Queries, userID uuid.UUID, name, phone, avatar, locale string) (repository.User, error) {
	return queries.UpdateUserProfile(ctx, repository.UpdateUserProfileParams{
		ID:     userID,
		Name:   name,
		Phone:  phone,
		Avatar: avatar,
		Locale: locale,
	})
}

// ChangePassword verifies the current password, stores the new hash and revokes every other device
// and OAuth connection. The caller re-mints the current session's cookie.
func ChangePassword(ctx context.Context, queries *repository.Queries, userID uuid.UUID, currentPassword, newPassword string, currentSessionID uuid.UUID) (repository.User, error) {
	user, err := queries.GetUserById(ctx, userID)
	if err != nil {
		return repository.User{}, ErrUserNotFound
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return repository.User{}, ErrNoPassword
	}
	if !ComparePassword(user.Password, currentPassword) {
		return repository.User{}, ErrCurrentPassword
	}

	password, err := HashPassword(newPassword)
	if err != nil {
		return repository.User{}, err
	}

	rows, err := queries.UpdateUserPassword(ctx, repository.UpdateUserPasswordParams{
		ID:          user.ID,
		Password:    password,
		OldPassword: user.Password,
	})
	if err != nil {
		return repository.User{}, err
	}
	if rows == 0 {
		return repository.User{}, ErrPasswordChanged
	}

	// revoke every other device; the current one keeps working with a re-minted token
	if err := queries.RevokeOtherUserSessions(ctx, repository.RevokeOtherUserSessionsParams{
		UserID: userID,
		ID:     currentSessionID,
	}); err != nil {
		return repository.User{}, err
	}
	oauthdomain.RevokeConnectionsForUser(ctx, queries, userID)

	return queries.GetUserById(ctx, userID)
}

// ChangeEmail verifies the password, re-keys the activity history onto the new address and revokes
// every session. The caller sends the verification email and clears the cookie.
func ChangeEmail(ctx context.Context, queries *repository.Queries, userID uuid.UUID, password, newEmail string) (repository.User, error) {
	user, err := queries.GetUserById(ctx, userID)
	if err != nil {
		return repository.User{}, ErrUserNotFound
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		return repository.User{}, ErrNoPassword
	}
	if !ComparePassword(user.Password, password) {
		return repository.User{}, ErrWrongPassword
	}
	if newEmail == user.Email {
		return repository.User{}, ErrSameEmail
	}

	rows, err := queries.UpdateUserEmail(ctx, repository.UpdateUserEmailParams{
		ID:       user.ID,
		Email:    newEmail,
		Password: user.Password,
	})
	if err != nil {
		if dbx.IsUniqueViolation(err) {
			return repository.User{}, ErrEmailInUse
		}
		return repository.User{}, err
	}
	if rows == 0 {
		return repository.User{}, ErrPasswordChanged
	}

	// activity logs are keyed by email: re-key them so the history survives the change (best-effort).
	_ = queries.UpdateActivityUserEmail(ctx, repository.UpdateActivityUserEmailParams{UserEmail: user.Email, UserEmail_2: newEmail})

	if err := queries.RevokeAllUserSessions(ctx, userID); err != nil {
		return repository.User{}, err
	}

	return queries.GetUserById(ctx, userID)
}

// DeleteAccount soft-deletes a user who no longer owns any workspace, revoking sessions and
// agent connections so nothing survives the deletion.
func DeleteAccount(ctx context.Context, queries *repository.Queries, userID uuid.UUID) error {
	owned, err := queries.CountWorkspacesOwnedByUser(ctx, userID)
	if err != nil {
		return err
	}
	if owned > 0 {
		return ErrOwnsWorkspaces
	}

	rows, err := queries.SoftDeleteUser(ctx, userID)
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrUserNotFound
	}
	_ = queries.RevokeAllUserSessions(ctx, userID)
	// external agent connections are not sessions: their OAuth tokens would survive the soft delete and keep acting.
	oauthdomain.RevokeConnectionsForUser(ctx, queries, userID)
	return nil
}

func ListSessions(ctx context.Context, queries *repository.Queries, userID uuid.UUID) ([]repository.UserSession, error) {
	return queries.ListUserSessions(ctx, userID)
}

// RevokeSession revokes one of the user's sessions and reports whether it existed.
func RevokeSession(ctx context.Context, queries *repository.Queries, userID, sessionID uuid.UUID) (bool, error) {
	rows, err := queries.RevokeUserSession(ctx, repository.RevokeUserSessionParams{ID: sessionID, UserID: userID})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}
