package authn

import (
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"context"
	"strings"
	"time"

	"bizMate/internal/data/repository"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type Claims struct {
	Email        string `json:"email"`
	UserID       string `json:"userId"`
	Avatar       string `json:"avatar"`
	TokenVersion int64  `json:"tokenVersion"`
	// SessionID names the user_sessions row that can be revoked.
	SessionID string `json:"sessionId"`
	jwt.RegisteredClaims
}

func GenerateJWT(userId uuid.UUID, email string, avatar string, tokenVersion int64, sessionId uuid.UUID) (string, error) {
	expirationTime := time.Now().Add(24 * time.Hour)
	claims := &Claims{
		Email:        email,
		Avatar:       avatar,
		UserID:       userId.String(),
		TokenVersion: tokenVersion,
		SessionID:    sessionId.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(env.Env.SessionSecret))
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

// sessionSnapshot is the single row the auth middleware needs per request.
type sessionSnapshot struct {
	session      repository.UserSession
	tokenVersion int64
}

// fetchSession is a var so unit tests run without a database; a nil workspace skips the membership join.
var fetchSession = func(ctx context.Context, sessionID uuid.UUID, workspaceID uuid.UUID) (sessionSnapshot, error) {
	queries, err := httpx.QueriesFromContextErr(ctx)
	if err != nil {
		return sessionSnapshot{}, err
	}

	if workspaceID == uuid.Nil {
		row, err := queries.GetUserSessionWithTokenVersion(ctx, sessionID)
		if err != nil {
			return sessionSnapshot{}, err
		}
		return sessionSnapshot{
			session:      repository.UserSession{ID: row.ID, UserID: row.UserID, LastSeenAt: row.LastSeenAt, Revoked: row.Revoked},
			tokenVersion: row.TokenVersion,
		}, nil
	}

	row, err := queries.GetUserSessionWithTokenVersionForWorkspace(ctx, repository.GetUserSessionWithTokenVersionForWorkspaceParams{
		ID:          sessionID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return sessionSnapshot{}, err
	}
	return sessionSnapshot{
		session:      repository.UserSession{ID: row.ID, UserID: row.UserID, LastSeenAt: row.LastSeenAt, Revoked: row.Revoked},
		tokenVersion: row.TokenVersion,
	}, nil
}

// touchUserSession is a var so unit tests can run without a database.
var touchUserSession = func(ctx context.Context, queries *repository.Queries, sessionID uuid.UUID) {
	if queries == nil {
		return
	}
	_ = queries.TouchUserSession(ctx, sessionID)
}

const sessionTouchInterval = 5 * time.Minute

func shouldTouchSession(lastSeenAt time.Time, now time.Time) bool {
	return !lastSeenAt.IsZero() && now.Sub(lastSeenAt) > sessionTouchInterval
}

func parseTokenToClaims(tokenString string) (*Claims, error) {
	// Go quotes cookie values containing spaces ("Bearer <jwt>"), and the frontend forwards the raw cookie as Authorization.
	tokenString = strings.Trim(strings.TrimSpace(tokenString), `"`)
	if len(tokenString) < 7 {
		return &Claims{}, nil
	}

	clientToken := tokenString[7:]
	token, err := jwt.ParseWithClaims(clientToken, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(env.Env.SessionSecret), nil
	})
	if err != nil {
		return &Claims{}, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok {
		return &Claims{}, err
	}
	return claims, nil
}

// ParseSessionFromToken returns the user and session ids from a raw cookie token, for handlers without auth middleware (logout).
func ParseSessionFromToken(token string) (uuid.UUID, uuid.UUID) {
	claims, err := parseTokenToClaims(token)
	if err != nil || claims == nil {
		return uuid.Nil, uuid.Nil
	}
	userID, _ := uuid.Parse(claims.UserID)
	sessionID, _ := uuid.Parse(claims.SessionID)
	return userID, sessionID
}
