package auth

import (
	"encoding/json"
	"io"
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

func beginPasskeyLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	reqBody := contracts.TwoFactorChallengeReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || !twoFactorChallengeMatches(user, email, tokenVersion) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	adapter, err := webauthnUserFor(r.Context(), queries, user)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if len(adapter.credentials) == 0 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "No passkeys registered for this account"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	assertion, session, err := wa.BeginLogin(adapter)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not start passkey login"))
	}
	if err := setCeremonyCookie(w, passkeyLoginPurpose, &user, session); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, assertion)
	return nil
}

func finishPasskeyLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	claims, session, err := readCeremonyCookie(r, passkeyLoginPurpose)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized)
	}
	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || user.TokenVersion != claims.TokenVersion {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	adapter, err := webauthnUserFor(r.Context(), queries, user)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	credential, err := wa.ValidateLogin(adapter, *session, parsed)
	if err != nil {
		authn.RecordLoginFailure(user.Email)
		go jobs.LogError(passkey_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	// a non-advancing signature counter means the authenticator may be cloned
	if credential.Authenticator.CloneWarning {
		authn.RecordLoginFailure(user.Email)
		go jobs.LogError(passkey_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "authenticator clone warning"})
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	if err := updatePasskeyCredential(r, queries, credential); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	clearCeremonyCookie(w)

	if err := startSession(w, r, queries, user); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	authn.RecordLoginSuccess(user.Email)
	go jobs.LogInfo(passkey_login, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}

func updatePasskeyCredential(r *http.Request, queries *repository.Queries, credential *webauthn.Credential) error {
	encoded, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	return queries.UpdateUserPasskeyCredential(r.Context(), repository.UpdateUserPasskeyCredentialParams{
		CredentialID: credential.ID,
		Credential:   string(encoded),
	})
}

// beginPasskeyPrimaryLogin starts a discoverable assertion: no user known up front, authenticator picks passkey.
func beginPasskeyPrimaryLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	wa, err := webauthnInstance()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	assertion, session, err := wa.BeginDiscoverableLogin()
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not start passkey login"))
	}
	if err := setCeremonyCookie(w, passkeyPrimaryPurpose, nil, session); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, assertion)
	return nil
}

func finishPasskeyPrimaryLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	_, session, err := readCeremonyCookie(r, passkeyPrimaryPurpose)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	queries := httpx.QueriesFromContext(r.Context())
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}

	var loggedInUser repository.User
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		userID, err := uuid.FromBytes(userHandle)
		if err != nil {
			return nil, err
		}
		user, err := queries.GetUserById(r.Context(), userID)
		if err != nil {
			return nil, err
		}
		adapter, err := webauthnUserFor(r.Context(), queries, user)
		if err != nil {
			return nil, err
		}
		loggedInUser = user
		return adapter, nil
	}

	wa, err := webauthnInstance()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	credential, err := wa.ValidateDiscoverableLogin(handler, *session, parsed)
	if err != nil {
		if loggedInUser.Email != "" {
			authn.RecordLoginFailure(loggedInUser.Email)
		}
		go jobs.LogError(passkey_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	// a non-advancing signature counter means the authenticator may be cloned
	if credential.Authenticator.CloneWarning {
		authn.RecordLoginFailure(loggedInUser.Email)
		go jobs.LogError(passkey_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "authenticator clone warning"})
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	if err := updatePasskeyCredential(r, queries, credential); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	clearCeremonyCookie(w)

	// A user-verified passkey is already multi-factor; without verification it only proves possession, so 2FA still applies.
	userVerified := parsed.Response.AuthenticatorData.Flags.HasUserVerified()
	if loggedInUser.TwoFactorEnabled && !userVerified {
		challenge, err := generateTwoFactorChallenge(loggedInUser)
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
			contracts.TwoFactorChallenge{TwoFactorRequired: true, Challenge: challenge},
			i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication required"),
		))
		return nil
	}

	if !loggedInUser.EmailVerified {
		// same gate as password login: a passkey proves identity, not that the account's address is still the verified one
		return httpx.NewError(
			http.StatusForbidden,
			i18n.ToLocalStringCtx(r.Context(), "Please verify your email address before logging in. Check your inbox for the verification link."),
		)
	}

	if err := startSession(w, r, queries, loggedInUser); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	authn.RecordLoginSuccess(loggedInUser.Email)
	updateUserLocale(r, queries, &loggedInUser)
	go jobs.LogInfo(user_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(loggedInUser), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}

// publicConfig exposes non-sensitive deployment flags the web app renders.
