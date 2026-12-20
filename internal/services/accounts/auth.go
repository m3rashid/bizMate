package accounts

import (
	"context"
	"errors"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"
	oauthdomain "bizMate/internal/services/oauth"
	"bizMate/internal/services/usertokens"

	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailUnverified    = errors.New("email is not verified")
	ErrEmailTaken         = errors.New("email is already registered")
	ErrPasswordTooLong    = errors.New("password is too long")
	ErrInvalidResetToken  = errors.New("invalid or expired reset link")
)

// Login checks credentials without revealing whether the account exists: every miss runs a
// bcrypt comparison of the same cost and returns the same error.
func Login(ctx context.Context, queries *repository.Queries, email, password string) (repository.User, error) {
	user, err := queries.GetUserByEmail(ctx, email)
	if err != nil {
		_ = ComparePassword(DummyPasswordHash, password)
		return repository.User{}, ErrInvalidCredentials
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS {
		_ = ComparePassword(DummyPasswordHash, password)
		return repository.User{}, ErrInvalidCredentials
	}
	if !ComparePassword(user.Password, password) {
		return repository.User{}, ErrInvalidCredentials
	}
	// only revealed after a correct password, so it cannot be used to enumerate
	if !user.EmailVerified {
		return user, ErrEmailUnverified
	}
	return user, nil
}

type RegisterInput struct {
	Name     string
	Email    string
	Password string
	Phone    string
	Locale   string
}

// Register creates an unverified credential account; the caller sends the verification email.
func Register(ctx context.Context, queries *repository.Queries, input RegisterInput) (repository.User, error) {
	if ExceedsBcryptLimit(input.Password) {
		return repository.User{}, ErrPasswordTooLong
	}
	password, err := HashPassword(input.Password)
	if err != nil {
		return repository.User{}, err
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.User{}, err
	}

	user, err := queries.CreateUser(ctx, repository.CreateUserParams{
		Name:          input.Name,
		Email:         input.Email,
		Password:      password,
		Provider:      repository.PROVIDER_CREDENTIALS,
		Phone:         input.Phone,
		ID:            id,
		Avatar:        "",
		RefreshToken:  "",
		Locale:        input.Locale,
		EmailVerified: false,
	})
	if err != nil {
		if dbx.IsUniqueViolation(err) {
			return repository.User{}, ErrEmailTaken
		}
		return repository.User{}, err
	}
	return user, nil
}

// CanRecover requires verified credentials, so a mistyped signup address cannot hand the account to a stranger.
func CanRecover(user repository.User) bool {
	return user.Provider == repository.PROVIDER_CREDENTIALS && user.EmailVerified
}

// ResetToken is a parsed, not yet redeemed password-reset link.
type ResetToken struct {
	claims *usertokens.Claims
}

// ParseResetToken validates the link without touching the database.
func ParseResetToken(raw string) (ResetToken, error) {
	claims, err := usertokens.ParsePasswordReset(raw)
	if err != nil {
		return ResetToken{}, ErrInvalidResetToken
	}
	return ResetToken{claims: claims}, nil
}

// ResetPassword redeems the token, stores the new password and revokes sessions and agent connections.
func (t ResetToken) ResetPassword(ctx context.Context, queries *repository.Queries, newPassword string) (repository.User, error) {
	user, err := queries.GetUserById(ctx, t.claims.UserID())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.User{}, ErrInvalidResetToken
		}
		return repository.User{}, err
	}
	if user.Provider != repository.PROVIDER_CREDENTIALS || !t.claims.MatchesUser(user) {
		return repository.User{}, ErrInvalidResetToken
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
	// another request used this link (or changed the password) between read and update: the hash no longer matched.
	if rows == 0 {
		return repository.User{}, ErrInvalidResetToken
	}

	// the version bump already invalidates old tokens; revoke the rows too so the account page stops listing them as devices.
	_ = queries.RevokeAllUserSessions(ctx, user.ID)
	// a credential change also kills external agent connections: their OAuth tokens are not sessions and would keep working.
	oauthdomain.RevokeConnectionsForUser(ctx, queries, user.ID)

	return user, nil
}
