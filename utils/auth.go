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
	claims := getClaims(ctx)
	if claims == nil {
		ExpireTokenCookie(ctx)
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	userId, workspaceId := parseAndGetAuthLocals(claims, ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	// fail closed: the URL workspace must actually be one the user belongs to
	pgConn, err := GetPostgresDB()
	if err != nil {
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}
	member, err := repository.New(pgConn).IsUserWorkspaceMember(ctx.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil || !member {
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

// fetchUserTokenVersion is a var so unit tests can run without a database.
var fetchUserTokenVersion = func(ctx context.Context, userID uuid.UUID) (int64, error) {
	pgConn, err := GetPostgresDB()
	if err != nil {
		return 0, err
	}
	return repository.New(pgConn).GetUserTokenVersion(ctx, userID)
}

// tokenVersionMatches rejects sessions minted before a password change: the
// stored version is bumped in the same update that changes the password.
// Tokens without the claim decode as 0, so they die on the first bump.
func tokenVersionMatches(ctx *fiber.Ctx, claims *Claims) bool {
	userId, err := uuid.Parse(claims.UserID)
	if err != nil || userId == uuid.Nil {
		return false
	}
	version, err := fetchUserTokenVersion(ctx.Context(), userId)
	if err != nil {
		return false
	}
	return version == claims.TokenVersion
}

// fetchUserSession is a var so unit tests can run without a database.
var fetchUserSession = func(ctx context.Context, sessionID uuid.UUID) (repository.UserSession, error) {
	pgConn, err := GetPostgresDB()
	if err != nil {
		return repository.UserSession{}, err
	}
	return repository.New(pgConn).GetUserSession(ctx, sessionID)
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

// sessionMatches rejects tokens whose session row was revoked or belongs to
// another user; it is what makes "revoke this device" take effect immediately.
func sessionMatches(ctx *fiber.Ctx, claims *Claims) bool {
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil || sessionID == uuid.Nil {
		return false
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil || userID == uuid.Nil {
		return false
	}
	session, err := fetchUserSession(ctx.Context(), sessionID)
	if err != nil || session.Revoked || session.UserID != userID {
		return false
	}
	// keep the device list's "last seen" honest without a write per request
	if session.LastSeenAt.Valid && shouldTouchSession(session.LastSeenAt.Time, time.Now()) {
		go touchUserSession(context.Background(), sessionID)
	}
	ctx.Locals("sessionId", sessionID)
	return true
}

func GetSessionIdFromCtx(ctx *fiber.Ctx) uuid.UUID {
	return getId("sessionId", ctx)
}

func getClaims(ctx *fiber.Ctx) *Claims {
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
	if !tokenVersionMatches(ctx, claims) {
		return nil
	}
	if !sessionMatches(ctx, claims) {
		return nil
	}
	ctx.Locals("tokenVersion", claims.TokenVersion)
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
