package auth

import (
	"crypto/hmac"
	"errors"
	"net/http"
	"net/url"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	oauthservice "bizMate/internal/services/oauth"

	"github.com/google/uuid"
)

const oauthStateCookie = "oauth_state"

func beginAuth(w http.ResponseWriter, r *http.Request) error {
	provider, ok := oauthservice.LoginProviderByName(r.PathValue("provider"))
	if !ok {
		return httpx.NewError(http.StatusNotFound)
	}

	state, err := oauthservice.NewState()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	setAuthCookie(w, oauthStateCookie, state, int(oauthservice.StateTTL.Seconds()))

	http.Redirect(w, r, oauthservice.AuthorizeURL(provider, state), http.StatusFound)
	return nil
}

func authCallback(w http.ResponseWriter, r *http.Request) error {
	provider, ok := oauthservice.LoginProviderByName(r.PathValue("provider"))
	if !ok {
		return httpx.NewError(http.StatusNotFound)
	}

	state := r.URL.Query().Get("state")
	expectedState := oauthservice.ValidState(cookieValue(r, oauthStateCookie))
	removeAuthCookie(w, oauthStateCookie)
	if state == "" || expectedState == "" || !hmac.Equal([]byte(state), []byte(expectedState)) {
		http.Redirect(w, r, oauthservice.RedirectURL(false, "error=request_forged"), http.StatusFound)
		return nil
	}

	providerUser, err := oauthservice.FetchUser(r.Context(), provider, r.URL.Query().Get("code"))
	if err != nil {
		http.Redirect(w, r, oauthservice.RedirectURL(false, "error=auth_failed"), http.StatusFound)
		return nil
	}

	queries := httpx.QueriesFromContext(r.Context())
	dbUser, created, err := oauthservice.ResolveUser(r.Context(), queries, providerUser, i18n.LangFromContext(r.Context()))
	if err != nil {
		switch {
		case errors.Is(err, oauthservice.ErrEmailRegisteredWithPassword):
			go jobs.LogError(user_login, providerUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "oauth login attempted on credentials account"})
			http.Redirect(w, r, oauthservice.RedirectURL(false, "error=email_registered_with_password"), http.StatusFound)
		case errors.Is(err, oauthservice.ErrProviderEmailNotVerified):
			go jobs.LogError(user_login, providerUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "oauth login with unverified provider email"})
			http.Redirect(w, r, oauthservice.RedirectURL(false, "error=email_not_verified"), http.StatusFound)
		default:
			go jobs.LogErrorFor(user_register, providerUser.Email, uuid.Nil, repository.UserObjectType, err, repository.LogData{"provider": "google"})
			http.Redirect(w, r, oauthservice.RedirectURL(false, "error=internal_server_error"), http.StatusFound)
		}
		return nil
	}
	if created {
		go jobs.LogInfo(user_register, dbUser.Email, dbUser.ID, repository.UserObjectType, repository.LogData{"provider": "google"})
	}

	go addUserToCache(dbUser)
	updateUserLocale(r, queries, &dbUser)

	// the provider proves identity, but an enabled second factor is still asked for: hand the login page a challenge.
	if dbUser.TwoFactorEnabled && !isTrustedDevice(r, dbUser) {
		challenge, err := generateTwoFactorChallenge(dbUser)
		if err != nil {
			http.Redirect(w, r, oauthservice.RedirectURL(false, "error=internal_server_error"), http.StatusFound)
			return nil
		}
		http.Redirect(w, r, oauthservice.RedirectURL(true, "twoFactorRequired=true", "challenge="+url.QueryEscape(challenge)), http.StatusFound)
		return nil
	}

	if err := startSession(w, r, queries, dbUser); err != nil {
		http.Redirect(w, r, oauthservice.RedirectURL(false, "error=no_token"), http.StatusFound)
		return nil
	}

	// the session lives in the httpOnly cookie only - never in a redirect URL
	http.Redirect(w, r, oauthservice.RedirectURL(true), http.StatusFound)
	return nil
}

func logout(w http.ResponseWriter, r *http.Request) error {
	userEmail := authn.UserEmailFromContext(r.Context())

	// the route is public so logout always clears the cookie, but a valid session should also stop being listed as a device.
	if userID, sessionID := authn.ParseSessionFromToken(cookieValue(r, "token")); userID != uuid.Nil && sessionID != uuid.Nil {
		httpx.QueriesFromContext(r.Context()).RevokeUserSession(r.Context(), repository.RevokeUserSessionParams{ID: sessionID, UserID: userID})
	}

	removeCookie(w)
	go jobs.LogInfo(user_logout, userEmail, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Logged out successfully")))
	return nil
}
