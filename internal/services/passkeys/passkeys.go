// Package passkeys owns the WebAuthn ceremonies and credential persistence shared by
// registration, 2FA login and discoverable (passwordless) login.
package passkeys

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/services/twofactor"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	CeremonyDuration = 5 * time.Minute

	PurposeRegister = "passkey_register"
	PurposeLogin    = "passkey_login"
	PurposePrimary  = "passkey_primary"
)

func Enabled() bool {
	return env.Env.PasskeysEnabled
}

func Instance() (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPDisplayName: env.Env.AppName,
		RPID:          env.Env.WebauthnRpID,
		RPOrigins:     env.Env.WebauthnOrigins,
	})
}

// User adapts a repository user plus its stored credentials to the interface the WebAuthn library expects.
type User struct {
	User        repository.User
	Credentials []webauthn.Credential
}

func (u User) WebAuthnID() []byte {
	id := u.User.ID
	return id[:]
}

func (u User) WebAuthnName() string {
	return u.User.Email
}

func (u User) WebAuthnDisplayName() string {
	return u.User.Name
}

func (u User) WebAuthnCredentials() []webauthn.Credential {
	return u.Credentials
}

func loadCredentials(ctx context.Context, queries *repository.Queries, userID uuid.UUID) ([]webauthn.Credential, []repository.ListUserPasskeysRow, error) {
	rows, err := queries.ListUserPasskeys(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	credentials := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		var credential webauthn.Credential
		if err := json.Unmarshal([]byte(row.Credential), &credential); err != nil {
			continue
		}
		credentials = append(credentials, credential)
	}
	return credentials, rows, nil
}

func UserFor(ctx context.Context, queries *repository.Queries, user repository.User) (User, error) {
	credentials, _, err := loadCredentials(ctx, queries, user.ID)
	if err != nil {
		return User{}, err
	}
	return User{User: user, Credentials: credentials}, nil
}

// CeremonyClaims is the signed state between the begin and finish halves of a ceremony.
type CeremonyClaims struct {
	Purpose      string `json:"purpose"`
	UserID       string `json:"userId,omitempty"`
	TokenVersion int64  `json:"tokenVersion,omitempty"`
	Session      string `json:"session"`
	jwt.RegisteredClaims
}

func ceremonyKey() []byte {
	return twofactor.DeriveKey("webauthn-ceremony")
}

// SignCeremony encodes the WebAuthn session (and the user it belongs to) into a short-lived token.
func SignCeremony(purpose string, user *repository.User, session *webauthn.SessionData) (string, error) {
	encoded, err := json.Marshal(session)
	if err != nil {
		return "", err
	}
	claims := CeremonyClaims{
		Purpose: purpose,
		Session: base64.StdEncoding.EncodeToString(encoded),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(CeremonyDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	if user != nil {
		claims.UserID = user.ID.String()
		claims.TokenVersion = user.TokenVersion
	}
	return authn.SignClaims(claims, ceremonyKey())
}

func ParseCeremony(token, purpose string) (*CeremonyClaims, *webauthn.SessionData, error) {
	claims := &CeremonyClaims{}
	if err := authn.ParseClaims(token, ceremonyKey(), claims); err != nil || claims.Purpose != purpose {
		return nil, nil, ErrInvalidCeremony
	}
	raw, err := base64.StdEncoding.DecodeString(claims.Session)
	if err != nil {
		return nil, nil, ErrInvalidCeremony
	}
	session := &webauthn.SessionData{}
	if err := json.Unmarshal(raw, session); err != nil {
		return nil, nil, ErrInvalidCeremony
	}
	return claims, session, nil
}

// Name bounds the user-supplied passkey label.
func Name(raw string) string {
	name := []rune(raw)
	if len(name) == 0 {
		return "Passkey"
	}
	if len(name) > 50 {
		name = name[:50]
	}
	return string(name)
}

// UpdateCredential persists the authenticator's new signature counter after a successful login.
func UpdateCredential(ctx context.Context, queries *repository.Queries, credential *webauthn.Credential) error {
	encoded, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	return queries.UpdateUserPasskeyCredential(ctx, repository.UpdateUserPasskeyCredentialParams{
		CredentialID: credential.ID,
		Credential:   string(encoded),
	})
}
