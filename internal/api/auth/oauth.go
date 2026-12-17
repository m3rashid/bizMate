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

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

const (
	oauthStateCookie = "oauth_state"
	oauthStateTTL    = 10 * time.Minute
)

// oauthHTTPClient bounds the token and userinfo calls so a hung provider cannot hold a request forever.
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

// initOAuthProviders registers Google or OIDC (OAUTH_ISSUER_URL); issuer-derived URLs avoid startup discovery.
func initOAuthProviders() {
	if env.Env.OAuthIssuerUrl != "" {
		issuer := strings.TrimRight(env.Env.OAuthIssuerUrl, "/")
		oauthProviders["openid-connect"] = oauthProvider{
			config: &oauth2.Config{
				ClientID:     env.Env.GoogleOauthClientId,
				ClientSecret: env.Env.GoogleOauthClientSecret,
				RedirectURL:  env.Env.GoogleOauthCallbackUrl,
				Endpoint:     oauth2.Endpoint{AuthURL: issuer + "/authorize", TokenURL: issuer + "/token"},
				Scopes:       []string{"openid", "email", "profile"},
			},
			userInfoURL: issuer + "/userinfo",
		}
		return
	}

	oauthProviders["google"] = oauthProvider{
		config: &oauth2.Config{
			ClientID:     env.Env.GoogleOauthClientId,
			ClientSecret: env.Env.GoogleOauthClientSecret,
			RedirectURL:  env.Env.GoogleOauthCallbackUrl,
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

// signOAuthState binds the state cookie to the server secret so a sibling-origin cookie cannot drive login CSRF.
func signOAuthState(payload string) string {
	mac := hmac.New(sha256.New, []byte(env.Env.SessionSecret))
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

// validOAuthState checks cookie signature and expiry, returning the echoed nonce, or "" if unusable.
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

// oauthStateNonce is the random part of a signed state: only it reaches the provider; the cookie proves the browser.
func oauthStateNonce(state string) string {
	nonce, _, _ := strings.Cut(state, ".")
	return nonce
}

func beginAuth(w http.ResponseWriter, r *http.Request) error {
	provider, ok := oauthProviderByName(r.PathValue("provider"))
	if !ok {
		return httpx.NewError(http.StatusNotFound)
	}

	state, err := newOAuthState()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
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
		return oauthUser{}, httpx.NewError(http.StatusUnauthorized)
	}

	user := oauthUser{}
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		return oauthUser{}, err
	}
	user.RefreshToken = token.RefreshToken
	return user, nil
}

func getRedirectUrl(success bool, other ...string) string {
	url := env.Env.AuthClientCallback + shared.Ternary(success, "?success=true", "?success=false")
	for _, str := range other {
		url = url + "&" + str
	}
	return url
}

func authCallback(w http.ResponseWriter, r *http.Request) error {
	provider, ok := oauthProviderByName(r.PathValue("provider"))
	if !ok {
		return httpx.NewError(http.StatusNotFound)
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
	// an unverified address from the provider must not link an existing account (takeover); a fresh signup is fine.
	unverifiedEmail := authCallbackUser.EmailVerified != nil && !*authCallbackUser.EmailVerified

	toCreateNewUser := false

	pgConn, err := dbx.GetPostgresDB()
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
		go jobs.LogError(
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
		go jobs.LogError(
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
		id, err := shared.GenerateUuidV7()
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
			go jobs.LogErrorFor(user_register, authCallbackUser.Email, uuid.Nil, repository.UserObjectType, err, repository.LogData{"provider": "google"})
			http.Redirect(w, r, getRedirectUrl(false, "error=internal_server_error"), http.StatusFound)
			return nil
		}
		go jobs.LogInfo(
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

	// the provider proves identity, but an enabled second factor is still asked for: hand the login page a challenge.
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
	userEmail := authn.UserEmailFromContext(r.Context())

	// the route is public so logout always clears the cookie, but a valid session should also stop being listed as a device.
	if userID, sessionID := authn.ParseSessionFromToken(cookieValue(r, "token")); userID != uuid.Nil && sessionID != uuid.Nil {
		if pgConn, err := dbx.GetPostgresDB(); err == nil {
			repository.New(pgConn).RevokeUserSession(r.Context(), repository.RevokeUserSessionParams{ID: sessionID, UserID: userID})
		}
	}

	removeCookie(w)
	go jobs.LogInfo(user_logout, userEmail, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Logged out successfully")))
	return nil
}
