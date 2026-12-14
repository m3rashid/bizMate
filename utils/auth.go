package utils

import (
	"context"
	"strings"
	"time"

	"bizMate/i18n"
	"bizMate/repository"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func CheckCSRFForCookieAuth(ctx *fiber.Ctx) error {
	switch ctx.Method() {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return ctx.Next()
	}
	if ctx.Cookies("token") == "" {
		return ctx.Next()
	}

	origin := ctx.Get("Origin")
	if origin == "" || !strings.EqualFold(origin, Env.FrontendOrigin) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "Invalid request origin"))
	}
	return ctx.Next()
}

type Claims struct {
	Email        string `json:"email"`
	UserID       string `json:"userId"`
	Avatar       string `json:"avatar"`
	TokenVersion int64  `json:"tokenVersion"`
	// SessionID names the user_sessions row that can be revoked.
	SessionID string `json:"sessionId"`
	jwt.RegisteredClaims
}

func GetUserEmailFromCtx(ctx *fiber.Ctx) string {
	email := ctx.Locals("email")
	if email == nil {
		return ""
	}
	return email.(string)
}

// GetUserTokenVersionFromCtx returns the session version validated by the auth
// middleware, so re-issued tokens always carry the current version.
func GetUserTokenVersionFromCtx(ctx *fiber.Ctx) int64 {
	version, _ := ctx.Locals("tokenVersion").(int64)
	return version
}

func GetUserAndWorkspaceIdsOrZero(ctx *fiber.Ctx) (userId uuid.UUID, workspaceId uuid.UUID) {
	return getId("userId", ctx), getId("workspaceId", ctx)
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
	tokenString, err := token.SignedString([]byte(Env.SessionSecret))
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

func ExpireTokenCookie(ctx *fiber.Ctx) {
	ctx.Cookie(&fiber.Cookie{
		HTTPOnly: true,
		Name:     "token",
		Secure:   *Env.IsProduction,
		Domain:   Ternary(*Env.IsProduction, Env.CookieDomain, "localhost"),
		Path:     "/",
		SameSite: "Lax",
		MaxAge:   -1,
		Expires:  time.Now().Add(-time.Hour),
	})
}

func CheckAuthMiddlewareWithWorkspace(ctx *fiber.Ctx) error {
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil || workspaceId == uuid.Nil {
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	// one query proves both the session and the workspace membership
	claims := getClaims(ctx, workspaceId)
	if claims == nil {
		// distinguish "not a member" (keep the cookie) from a dead session
		// (expire it) only on the failure path
		if getClaims(ctx) == nil {
			ExpireTokenCookie(ctx)
		}
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	userId, _ := parseAndGetAuthLocals(claims, ctx)
	if userId == uuid.Nil {
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	setAuthLocals(ctx, claims.Email, userId, workspaceId, true)
	return ctx.Next()
}

func CheckAuthMiddlewareButAllowUnauthorized(ctx *fiber.Ctx) error {
	claims := getClaims(ctx)
	if claims == nil {
		return ctx.Next()
	}

	userId, workspaceId := parseAndGetAuthLocals(claims, ctx)
	if userId == uuid.Nil {
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	authorized := userId != uuid.Nil && workspaceId != uuid.Nil
	setAuthLocals(ctx, claims.Email, userId, workspaceId, authorized)

	return ctx.Next()
}

func CheckAuthMiddlewareWithoutWorkspace(ctx *fiber.Ctx) error {
	claims := getClaims(ctx)
	if claims == nil {
		ExpireTokenCookie(ctx)
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	userId, _ := parseAndGetAuthLocals(claims, ctx)
	if userId == uuid.Nil {
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	setAuthLocals(ctx, claims.Email, userId, uuid.Nil, true)
	return ctx.Next()
}

func parseAndGetAuthLocals(claims *Claims, ctx *fiber.Ctx) (uuid.UUID, uuid.UUID) {
	var userId uuid.UUID
	var workspaceId uuid.UUID

	wId := ctx.Params("workspaceId")
	if wId != "" {
		_workspaceId, err := uuid.Parse(wId)
		if err != nil {
			_workspaceId = uuid.Nil
		}
		workspaceId = _workspaceId
	}

	_userId, err := uuid.Parse(claims.UserID)
	if err != nil {
		_userId = uuid.Nil
	}
	userId = _userId

	return userId, workspaceId
}

func setAuthLocals(
	ctx *fiber.Ctx,
	email string,
	userId uuid.UUID,
	workspaceId uuid.UUID,
	authorized bool,
) {
	ctx.Locals("email", email)
	ctx.Locals("userId", userId)
	ctx.Locals("workspaceId", workspaceId)
	ctx.Locals("authorized", authorized)
}

// sessionSnapshot is the single row the auth middleware needs per request.
type sessionSnapshot struct {
	session      repository.UserSession
	tokenVersion int64
}

// fetchSession is a var so unit tests can run without a database. A nil
// workspace skips the membership join.
var fetchSession = func(ctx context.Context, sessionID uuid.UUID, workspaceID uuid.UUID) (sessionSnapshot, error) {
	pgConn, err := GetPostgresDB()
	if err != nil {
		return sessionSnapshot{}, err
	}
	queries := repository.New(pgConn)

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
var touchUserSession = func(ctx context.Context, sessionID uuid.UUID) {
	pgConn, err := GetPostgresDB()
	if err != nil {
		return
	}
	_ = repository.New(pgConn).TouchUserSession(ctx, sessionID)
}

const sessionTouchInterval = 5 * time.Minute

func shouldTouchSession(lastSeenAt time.Time, now time.Time) bool {
	return !lastSeenAt.IsZero() && now.Sub(lastSeenAt) > sessionTouchInterval
}

func GetSessionIdFromCtx(ctx *fiber.Ctx) uuid.UUID {
	return getId("sessionId", ctx)
}

// getClaims validates the token, its session row, the user's token version and
// (when a workspace is given) membership in one database round trip. Rejecting
// a bumped token version is what kills sessions minted before a password
// change; rejecting a revoked session is what makes "revoke this device" take
// effect immediately.
func getClaims(ctx *fiber.Ctx, workspaceID ...uuid.UUID) *Claims {
	workspaceId := uuid.Nil
	if len(workspaceID) > 0 {
		workspaceId = workspaceID[0]
	}

	token := ""
	tokenFromCookie := ctx.Cookies("token", "")
	tokenFromHeader := ctx.Get("Authorization", "")

	if tokenFromCookie != "" {
		token = tokenFromCookie
	} else if tokenFromHeader != "" {
		token = tokenFromHeader
	} else {
		return nil
	}

	claims, err := parseTokenToClaims(token)
	if err != nil {
		return nil
	}
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil || sessionID == uuid.Nil {
		return nil
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil || userID == uuid.Nil {
		return nil
	}

	snapshot, err := fetchSession(ctx.Context(), sessionID, workspaceId)
	if err != nil || snapshot.session.Revoked || snapshot.session.UserID != userID || snapshot.tokenVersion != claims.TokenVersion {
		return nil
	}

	// keep the device list's "last seen" honest without a write per request
	if snapshot.session.LastSeenAt.Valid && shouldTouchSession(snapshot.session.LastSeenAt.Time, time.Now()) {
		go touchUserSession(context.Background(), sessionID)
	}
	ctx.Locals("sessionId", sessionID)
	ctx.Locals("tokenVersion", snapshot.tokenVersion)
	return claims
}

func getId(key string, ctx *fiber.Ctx) uuid.UUID {
	_id := ctx.Locals(key)
	if _id == nil {
		return uuid.Nil
	}

	id, ok := _id.(uuid.UUID)
	if !ok {
		return uuid.Nil
	}
	return id
}

func parseTokenToClaims(tokenString string) (*Claims, error) {
	if len(tokenString) < 7 {
		return &Claims{}, nil
	}

	clientToken := tokenString[7:]
	token, err := jwt.ParseWithClaims(clientToken, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(Env.SessionSecret), nil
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

// ParseSessionFromToken returns the user and session ids carried by a raw
// cookie token, for handlers that run without the auth middleware (logout).
func ParseSessionFromToken(token string) (uuid.UUID, uuid.UUID) {
	claims, err := parseTokenToClaims(token)
	if err != nil || claims == nil {
		return uuid.Nil, uuid.Nil
	}
	userID, _ := uuid.Parse(claims.UserID)
	sessionID, _ := uuid.Parse(claims.SessionID)
	return userID, sessionID
}
