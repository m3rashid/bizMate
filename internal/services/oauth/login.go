package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

const StateTTL = 10 * time.Minute

var (
	ErrProviderAuth                = errors.New("provider authentication failed")
	ErrEmailRegisteredWithPassword = errors.New("email is registered with a password")
	ErrProviderEmailNotVerified    = errors.New("provider email is not verified")
	ErrUserCreation                = errors.New("user creation failed")
)

// loginHTTPClient bounds the token and userinfo calls so a hung provider cannot hold a request forever.
var loginHTTPClient = &http.Client{Timeout: 10 * time.Second}

type LoginProvider struct {
	Config      *oauth2.Config
	UserInfoURL string
}

// LoginUser is the subset of OIDC userinfo claims the app links on.
type LoginUser struct {
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	RefreshToken  string `json:"-"`
}

var loginProviders = map[string]LoginProvider{}

// InitLoginProviders registers Google or OIDC (OAUTH_ISSUER_URL); issuer-derived URLs avoid startup discovery.
func InitLoginProviders() {
	if env.Env.OAuthIssuerUrl != "" {
		issuer := strings.TrimRight(env.Env.OAuthIssuerUrl, "/")
		loginProviders["openid-connect"] = LoginProvider{
			Config: &oauth2.Config{
				ClientID:     env.Env.GoogleOauthClientId,
				ClientSecret: env.Env.GoogleOauthClientSecret,
				RedirectURL:  env.Env.GoogleOauthCallbackUrl,
				Endpoint:     oauth2.Endpoint{AuthURL: issuer + "/authorize", TokenURL: issuer + "/token"},
				Scopes:       []string{"openid", "email", "profile"},
			},
			UserInfoURL: issuer + "/userinfo",
		}
		return
	}

	loginProviders["google"] = LoginProvider{
		Config: &oauth2.Config{
			ClientID:     env.Env.GoogleOauthClientId,
			ClientSecret: env.Env.GoogleOauthClientSecret,
			RedirectURL:  env.Env.GoogleOauthCallbackUrl,
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
				TokenURL: "https://oauth2.googleapis.com/token",
			},
			Scopes: []string{"openid", "email", "profile"},
		},
		UserInfoURL: "https://openidconnect.googleapis.com/v1/userinfo",
	}
}

func LoginProviderByName(name string) (LoginProvider, bool) {
	provider, ok := loginProviders[name]
	return provider, ok
}

// signState binds the state cookie to the server secret so a sibling-origin cookie cannot drive login CSRF.
func signState(payload string) string {
	mac := hmac.New(sha256.New, []byte(env.Env.SessionSecret))
	mac.Write([]byte("oauth-state:" + payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func NewState() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	payload := hex.EncodeToString(buf) + "." + strconv.FormatInt(time.Now().Add(StateTTL).Unix(), 10)
	return payload + "." + signState(payload), nil
}

// ValidState checks cookie signature and expiry, returning the echoed nonce, or "" if unusable.
func ValidState(cookieValue string) string {
	parts := strings.Split(cookieValue, ".")
	if len(parts) != 3 {
		return ""
	}
	payload := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(signState(payload)), []byte(parts[2])) {
		return ""
	}
	expiresAt, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > expiresAt {
		return ""
	}
	return parts[0]
}

// StateNonce is the random part of a signed state: only it reaches the provider; the cookie proves the browser.
func StateNonce(state string) string {
	nonce, _, _ := strings.Cut(state, ".")
	return nonce
}

// FetchUser exchanges the code for a token and reads the userinfo claims.
func FetchUser(ctx context.Context, provider LoginProvider, code string) (LoginUser, error) {
	token, err := provider.Config.Exchange(ctx, code)
	if err != nil {
		return LoginUser{}, ErrProviderAuth
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.UserInfoURL, nil)
	if err != nil {
		return LoginUser{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)

	res, err := loginHTTPClient.Do(req)
	if err != nil {
		return LoginUser{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return LoginUser{}, ErrProviderAuth
	}

	user := LoginUser{}
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		return LoginUser{}, err
	}
	user.RefreshToken = token.RefreshToken
	return user, nil
}

func RedirectURL(success bool, other ...string) string {
	target := env.Env.AuthClientCallback + shared.Ternary(success, "?success=true", "?success=false")
	for _, str := range other {
		target = target + "&" + str
	}
	return target
}

// ResolveUser links the provider identity to an account or creates one, reporting whether it created it.
// It refuses to attach an OAuth identity to an existing password account or to an unverified provider address.
func ResolveUser(ctx context.Context, queries *repository.Queries, providerUser LoginUser, locale string) (repository.User, bool, error) {
	email := shared.NormalizeEmail(providerUser.Email)
	if email == "" {
		return repository.User{}, false, ErrProviderAuth
	}
	// an unverified address from the provider must not link an existing account (takeover); a fresh signup is fine.
	unverifiedEmail := providerUser.EmailVerified != nil && !*providerUser.EmailVerified

	dbUser, err := queries.GetUserByEmail(ctx, email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return repository.User{}, false, err
	}
	if err == nil {
		if dbUser.Provider != repository.PROVIDER_GOOGLE {
			// email already registered with a password: never hand that account to an OAuth identity
			return repository.User{}, false, ErrEmailRegisteredWithPassword
		}
		if unverifiedEmail {
			return repository.User{}, false, ErrProviderEmailNotVerified
		}
		return dbUser, false, nil
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.User{}, false, err
	}
	newUser, err := queries.CreateUser(ctx, repository.CreateUserParams{
		ID:            id,
		Email:         email,
		Password:      "",
		Name:          providerUser.Name,
		Provider:      repository.PROVIDER_GOOGLE,
		RefreshToken:  providerUser.RefreshToken,
		Phone:         "",
		Avatar:        providerUser.Picture,
		Locale:        locale,
		EmailVerified: true, // the provider already proved the user owns this address
	})
	if err != nil {
		return repository.User{}, false, ErrUserCreation
	}
	return newUser, true, nil
}

// AuthorizeURL is the provider redirect for a signed state.
func AuthorizeURL(provider LoginProvider, state string) string {
	return provider.Config.AuthCodeURL(StateNonce(state), oauth2.AccessTypeOnline)
}
