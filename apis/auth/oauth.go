package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

const (
	oauthStateCookie = "oauth_state"
	oauthStateTTL    = 10 * time.Minute
)

// oauthHTTPClient bounds the token and userinfo calls so a hung provider
// cannot hold a request forever.
var oauthHTTPClient = &http.Client{Timeout: 10 * time.Second}

type oauthProvider struct {
	config      *oauth2.Config
	userInfoURL string
}

type oauthUser struct {
	Email        string `json:"email"`
	Name         string `json:"name"`
	Picture      string `json:"picture"`
	RefreshToken string `json:"-"`
}

var oauthProviders = map[string]oauthProvider{}

// initOAuthProviders registers the providers reachable at /api/auth/:provider.
// Google in real deployments; a generic OIDC issuer (the e2e mock) when
// OAUTH_ISSUER_URL is set. URLs are derived from the issuer so startup makes no
// discovery request and the provider works before the mock is fully up.
func initOAuthProviders() {
	if utils.Env.OAuthIssuerUrl != "" {
		issuer := strings.TrimRight(utils.Env.OAuthIssuerUrl, "/")
		oauthProviders["openid-connect"] = oauthProvider{
			config: &oauth2.Config{
				ClientID:     utils.Env.GoogleOauthClientId,
				ClientSecret: utils.Env.GoogleOauthClientSecret,
				RedirectURL:  utils.Env.GoogleOauthCallbackUrl,
				Endpoint:     oauth2.Endpoint{AuthURL: issuer + "/authorize", TokenURL: issuer + "/token"},
				Scopes:       []string{"openid", "email", "profile"},
			},
			userInfoURL: issuer + "/userinfo",
		}
		return
	}

	oauthProviders["google"] = oauthProvider{
		config: &oauth2.Config{
			ClientID:     utils.Env.GoogleOauthClientId,
			ClientSecret: utils.Env.GoogleOauthClientSecret,
			RedirectURL:  utils.Env.GoogleOauthCallbackUrl,
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
				TokenURL: "https://oauth2.googleapis.com/token",
			},
			Scopes: []string{"openid", "email", "profile"},
		},
		userInfoURL: "https://openidconnect.googleapis.com/v1/userinfo",
	}
}

func oauthProviderByName(name string) (oauthProvider, bool) {
	provider, ok := oauthProviders[name]
	return provider, ok
}

// signOAuthState binds the state cookie to the server secret, so a cookie
// planted by a sibling origin cannot drive a login-CSRF flow.
func signOAuthState(payload string) string {
	mac := hmac.New(sha256.New, []byte(utils.Env.SessionSecret))
	mac.Write([]byte("oauth-state:" + payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func newOAuthState() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	payload := hex.EncodeToString(buf) + "." + strconv.FormatInt(time.Now().Add(oauthStateTTL).Unix(), 10)
	return payload + "." + signOAuthState(payload), nil
}

// validOAuthState verifies the cookie signature and expiry and returns the
// nonce the provider must echo back, or "" when the cookie is unusable.
func validOAuthState(cookieValue string) string {
	parts := strings.Split(cookieValue, ".")
	if len(parts) != 3 {
		return ""
	}
	payload := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(signOAuthState(payload)), []byte(parts[2])) {
		return ""
	}
	expiresAt, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > expiresAt {
		return ""
	}
	return parts[0]
}

// oauthStateNonce is the random part of a signed state value: it is the only
// piece sent to the provider, so the cookie (nonce + expiry + signature) is
// what proves the callback belongs to this browser.
func oauthStateNonce(state string) string {
	nonce, _, _ := strings.Cut(state, ".")
	return nonce
}

func beginAuth(ctx *fiber.Ctx) error {
	provider, ok := oauthProviderByName(ctx.Params("provider"))
	if !ok {
		return fiber.NewError(fiber.StatusNotFound)
	}

	state, err := newOAuthState()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	setAuthCookie(ctx, oauthStateCookie, state, int(oauthStateTTL.Seconds()))

	return ctx.Redirect(provider.config.AuthCodeURL(oauthStateNonce(state), oauth2.AccessTypeOnline), fiber.StatusFound)
}

// fetchOAuthUser exchanges the code for a token and reads the userinfo claims.
func fetchOAuthUser(ctx context.Context, provider oauthProvider, code string) (oauthUser, error) {
	token, err := provider.config.Exchange(ctx, code)
	if err != nil {
		return oauthUser{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.userInfoURL, nil)
	if err != nil {
		return oauthUser{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)

	res, err := oauthHTTPClient.Do(req)
	if err != nil {
		return oauthUser{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return oauthUser{}, fiber.NewError(fiber.StatusUnauthorized)
	}

	user := oauthUser{}
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		return oauthUser{}, err
	}
	user.RefreshToken = token.RefreshToken
	return user, nil
}

func getRedirectUrl(success bool, other ...string) string {
	url := utils.Env.AuthClientCallback + utils.Ternary(success, "?success=true", "?success=false")
	for _, str := range other {
		url = url + "&" + str
	}
	return url
}

func authCallback(ctx *fiber.Ctx) error {
	provider, ok := oauthProviderByName(ctx.Params("provider"))
	if !ok {
		return fiber.NewError(fiber.StatusNotFound)
	}

	state := ctx.Query("state")
	expectedState := validOAuthState(ctx.Cookies(oauthStateCookie))
	removeAuthCookie(ctx, oauthStateCookie)
	if state == "" || expectedState == "" || !hmac.Equal([]byte(state), []byte(expectedState)) {
		return ctx.Redirect(getRedirectUrl(false, "error=request_forged"))
	}

	reqCtx := context.WithValue(ctx.Context(), oauth2.HTTPClient, oauthHTTPClient)
	authCallbackUser, err := fetchOAuthUser(reqCtx, provider, ctx.Query("code"))
	if err != nil {
		return ctx.Redirect(getRedirectUrl(false, "error=auth_failed"))
	}
	authCallbackUser.Email = normalizeEmail(authCallbackUser.Email)
	if authCallbackUser.Email == "" {
		return ctx.Redirect(getRedirectUrl(false, "error=auth_failed"))
	}

	toCreateNewUser := false

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
	}

	queries := repository.New(pgConn)
	dbUser, err := queries.GetUserByEmail(ctx.Context(), authCallbackUser.Email)
	if err != nil {
		toCreateNewUser = true
	}

	if dbUser.ID == uuid.Nil {
		toCreateNewUser = true
	}

	if !toCreateNewUser && dbUser.Provider != repository.PROVIDER_GOOGLE {
		// email already registered with a password: never hand that account to an OAuth identity
		go utils.LogError(
			user_login,
			authCallbackUser.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "oauth login attempted on credentials account"},
		)
		return ctx.Redirect(getRedirectUrl(false, "error=email_registered_with_password"))
	}

	if toCreateNewUser {
		id, err := utils.GenerateUuidV7()
		if err != nil {
			return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
		}

		_newUser := repository.CreateUserParams{
			ID:            id,
			Email:         authCallbackUser.Email,
			Password:      "",
			Name:          authCallbackUser.Name,
			Provider:      repository.PROVIDER_GOOGLE,
			RefreshToken:  authCallbackUser.RefreshToken,
			Phone:         "",
			Avatar:        authCallbackUser.Picture,
			Locale:        i18n.LangFromCtx(ctx),
			EmailVerified: true, // the provider already proved the user owns this address
		}

		newUser, err := queries.CreateUser(ctx.Context(), _newUser)
		if err != nil {
			go utils.LogError(
				user_register,
				authCallbackUser.Email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"provider": "google", "error": err.Error()},
			)
			return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
		}
		go utils.LogInfo(
			user_register,
			authCallbackUser.Email,
			newUser.ID,
			repository.UserObjectType,
			repository.LogData{"provider": "google"},
		)
		dbUser = newUser
	}

	go addUserToCache(dbUser)
	updateUserLocale(ctx, queries, &dbUser)

	// the OAuth provider proves who the user is, but an enabled second factor
	// must still be asked for: hand the login page a challenge instead of a session
	if dbUser.TwoFactorEnabled && !isTrustedDevice(ctx, dbUser) {
		challenge, err := generateTwoFactorChallenge(dbUser)
		if err != nil {
			return ctx.Redirect(getRedirectUrl(false, "error=internal_server_error"))
		}
		return ctx.Redirect(getRedirectUrl(true, "twoFactorRequired=true", "challenge="+url.QueryEscape(challenge)))
	}

	if err := startSession(ctx, queries, dbUser); err != nil {
		return ctx.Redirect(getRedirectUrl(false, "error=no_token"))
	}

	// the session lives in the httpOnly cookie only — never in a redirect URL
	return ctx.Redirect(getRedirectUrl(true))
}

func logout(ctx *fiber.Ctx) error {
	userEmail := utils.GetUserEmailFromCtx(ctx)

	// the route is public so logout always clears the cookie, but a valid
	// session should also stop being listed as an active device
	if userID, sessionID := utils.ParseSessionFromToken(ctx.Cookies("token")); userID != uuid.Nil && sessionID != uuid.Nil {
		if pgConn, err := utils.GetPostgresDB(); err == nil {
			repository.New(pgConn).RevokeUserSession(ctx.Context(), repository.RevokeUserSessionParams{ID: sessionID, UserID: userID})
		}
	}

	removeCookie(ctx)
	go utils.LogInfo(user_logout, userEmail, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Logged out successfully")),
	)
}
