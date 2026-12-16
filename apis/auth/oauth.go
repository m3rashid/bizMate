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
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	RefreshToken  string `json:"-"`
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

func beginAuth(w http.ResponseWriter, r *http.Request) error {
	provider, ok := oauthProviderByName(r.PathValue("provider"))
	if !ok {
		return utils.NewError(http.StatusNotFound)
	}

	state, err := newOAuthState()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	setAuthCookie(w, oauthStateCookie, state, int(oauthStateTTL.Seconds()))

	http.Redirect(w, r, provider.config.AuthCodeURL(oauthStateNonce(state), oauth2.AccessTypeOnline), http.StatusFound)
	return nil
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
		return oauthUser{}, utils.NewError(http.StatusUnauthorized)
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

func authCallback(w http.ResponseWriter, r *http.Request) error {
	provider, ok := oauthProviderByName(r.PathValue("provider"))
	if !ok {
		return utils.NewError(http.StatusNotFound)
	}

	state := r.URL.Query().Get("state")
	expectedState := validOAuthState(cookieValue(r, oauthStateCookie))
	removeAuthCookie(w, oauthStateCookie)
	if state == "" || expectedState == "" || !hmac.Equal([]byte(state), []byte(expectedState)) {
		http.Redirect(w, r, getRedirectUrl(false, "error=request_forged"), http.StatusFound)
		return nil
	}

	reqCtx := context.WithValue(r.Context(), oauth2.HTTPClient, oauthHTTPClient)
	authCallbackUser, err := fetchOAuthUser(reqCtx, provider, r.URL.Query().Get("code"))
	if err != nil {
		http.Redirect(w, r, getRedirectUrl(false, "error=auth_failed"), http.StatusFound)
		return nil
	}
	authCallbackUser.Email = normalizeEmail(authCallbackUser.Email)
	if authCallbackUser.Email == "" {
		http.Redirect(w, r, getRedirectUrl(false, "error=auth_failed"), http.StatusFound)
		return nil
	}
	// a provider that says the address is unverified must not be trusted to
	// link an existing account (that would be takeover); a fresh signup is fine
	unverifiedEmail := authCallbackUser.EmailVerified != nil && !*authCallbackUser.EmailVerified

	toCreateNewUser := false

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		http.Redirect(w, r, getRedirectUrl(false, "error=internal_server_error"), http.StatusFound)
		return nil
	}

	queries := repository.New(pgConn)
	dbUser, err := queries.GetUserByEmail(r.Context(), authCallbackUser.Email)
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
		http.Redirect(w, r, getRedirectUrl(false, "error=email_registered_with_password"), http.StatusFound)
		return nil
	}

	if !toCreateNewUser && unverifiedEmail {
		go utils.LogError(
			user_login,
			authCallbackUser.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "oauth login with unverified provider email"},
		)
		http.Redirect(w, r, getRedirectUrl(false, "error=email_not_verified"), http.StatusFound)
		return nil
	}

	if toCreateNewUser {
		id, err := utils.GenerateUuidV7()
		if err != nil {
			http.Redirect(w, r, getRedirectUrl(false, "error=internal_server_error"), http.StatusFound)
			return nil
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
			Locale:        i18n.LangFromContext(r.Context()),
			EmailVerified: true, // the provider already proved the user owns this address
		}

		newUser, err := queries.CreateUser(r.Context(), _newUser)
		if err != nil {
			go utils.LogError(
				user_register,
				authCallbackUser.Email,
				uuid.Nil,
				repository.UserObjectType,
				repository.LogData{"provider": "google", "error": err.Error()},
			)
			http.Redirect(w, r, getRedirectUrl(false, "error=internal_server_error"), http.StatusFound)
			return nil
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
	updateUserLocale(r, queries, &dbUser)

	// the OAuth provider proves who the user is, but an enabled second factor
	// must still be asked for: hand the login page a challenge instead of a session
	if dbUser.TwoFactorEnabled && !isTrustedDevice(r, dbUser) {
		challenge, err := generateTwoFactorChallenge(dbUser)
		if err != nil {
			http.Redirect(w, r, getRedirectUrl(false, "error=internal_server_error"), http.StatusFound)
			return nil
		}
		http.Redirect(w, r, getRedirectUrl(true, "twoFactorRequired=true", "challenge="+url.QueryEscape(challenge)), http.StatusFound)
		return nil
	}

	if err := startSession(w, r, queries, dbUser); err != nil {
		http.Redirect(w, r, getRedirectUrl(false, "error=no_token"), http.StatusFound)
		return nil
	}

	// the session lives in the httpOnly cookie only — never in a redirect URL
	http.Redirect(w, r, getRedirectUrl(true), http.StatusFound)
	return nil
}

func logout(w http.ResponseWriter, r *http.Request) error {
	userEmail := utils.UserEmailFromContext(r.Context())

	// the route is public so logout always clears the cookie, but a valid
	// session should also stop being listed as an active device
	if userID, sessionID := utils.ParseSessionFromToken(cookieValue(r, "token")); userID != uuid.Nil && sessionID != uuid.Nil {
		if pgConn, err := utils.GetPostgresDB(); err == nil {
			repository.New(pgConn).RevokeUserSession(r.Context(), repository.RevokeUserSessionParams{ID: sessionID, UserID: userID})
		}
	}

	removeCookie(w)
	go utils.LogInfo(user_logout, userEmail, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Logged out successfully")))
	return nil
}
