package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/passkeys"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

const (
	add_passkey    = "add_passkey"
	remove_passkey = "remove_passkey"
	passkey_login  = "passkey_login"

	webauthnCeremonyCookieName = "webauthn_ceremony"
)

func setCeremonyCookie(w http.ResponseWriter, purpose string, user *repository.User, session *webauthn.SessionData) error {
	token, err := passkeys.SignCeremony(purpose, user, session)
	if err != nil {
		return err
	}
	setAuthCookie(w, webauthnCeremonyCookieName, token, int(passkeys.CeremonyDuration.Seconds()))
	return nil
}

func readCeremonyCookie(r *http.Request, purpose string) (*passkeys.CeremonyClaims, *webauthn.SessionData, error) {
	token := cookieValue(r, webauthnCeremonyCookieName)
	if token == "" {
		return nil, nil, httpx.NewError(http.StatusUnauthorized)
	}
	claims, session, err := passkeys.ParseCeremony(token, purpose)
	if err != nil {
		return nil, nil, httpx.NewError(http.StatusUnauthorized)
	}
	return claims, session, nil
}

func clearCeremonyCookie(w http.ResponseWriter) {
	removeAuthCookie(w, webauthnCeremonyCookieName)
}

func passkeyDenied(r *http.Request) error {
	return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Passkeys are not enabled"))
}

func listPasskeys(w http.ResponseWriter, r *http.Request) error {
	if !passkeys.Enabled() {
		return passkeyDenied(r)
	}
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	rows, err := httpx.QueriesFromContext(r.Context()).ListUserPasskeys(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	passkeys := make([]contracts.AccountPasskey, 0, len(rows))
	for _, row := range rows {
		passkey := contracts.AccountPasskey{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt.Time}
		if row.LastUsedAt.Valid {
			lastUsed := row.LastUsedAt.Time
			passkey.LastUsedAt = &lastUsed
		}
		passkeys = append(passkeys, passkey)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(passkeys, i18n.ToLocalStringCtx(r.Context(), "Passkeys fetched successfully")))
	return nil
}

func beginPasskeyRegistration(w http.ResponseWriter, r *http.Request) error {
	if !passkeys.Enabled() {
		return passkeyDenied(r)
	}
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	reqBody := contracts.TwoFactorPasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}
	wa, err := passkeys.Instance()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	adapter, err := passkeys.UserFor(r.Context(), queries, user)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	creation, session, err := wa.BeginRegistration(adapter,
		// resident keys make the passkey discoverable for passwordless login
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not start passkey registration"))
	}
	if err := setCeremonyCookie(w, passkeys.PurposeRegister, &user, session); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, creation)
	return nil
}

func finishPasskeyRegistration(w http.ResponseWriter, r *http.Request) error {
	if !passkeys.Enabled() {
		return passkeyDenied(r)
	}
	claims, session, err := readCeremonyCookie(r, passkeys.PurposeRegister)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized)
	}
	// the ceremony cookie is not authority: it must belong to the registering session (a shared browser can keep an old one).
	if userID != authn.UserIDFromContext(r.Context()) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || user.TokenVersion != claims.TokenVersion {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	wa, err := passkeys.Instance()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	adapter, err := passkeys.UserFor(r.Context(), queries, user)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	credential, err := wa.CreateCredential(adapter, *session, parsed)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not register passkey"))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	credentialJSON, err := json.Marshal(credential)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	name := passkeys.Name(r.URL.Query().Get("name"))
	if err := queries.CreateUserPasskey(r.Context(), repository.CreateUserPasskeyParams{
		ID:           id,
		UserID:       user.ID,
		CredentialID: credential.ID,
		Credential:   string(credentialJSON),
		Name:         name,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	clearCeremonyCookie(w)

	go jobs.LogInfo(add_passkey, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"name": name})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.AccountPasskey{ID: id, Name: name, CreatedAt: time.Now()}, i18n.ToLocalStringCtx(r.Context(), "Passkey registered")))
	return nil
}

func deletePasskey(w http.ResponseWriter, r *http.Request) error {
	if !passkeys.Enabled() {
		return passkeyDenied(r)
	}
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	reqBody := contracts.DeletePasskeyReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}
	rows, err := queries.DeleteUserPasskey(r.Context(), repository.DeleteUserPasskeyParams{ID: reqBody.ID, UserID: userId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusNotFound)
	}

	go jobs.LogInfo(remove_passkey, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Passkey removed")))
	return nil
}

// beginPasskeyLogin starts a passkey assertion for the 2FA challenge.
