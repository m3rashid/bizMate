package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	add_passkey    = "add_passkey"
	remove_passkey = "remove_passkey"
	passkey_login  = "passkey_login"

	webauthnCeremonyCookieName = "webauthn_ceremony"
	webauthnCeremonyDuration   = 5 * time.Minute

	passkeyRegisterPurpose = "passkey_register"
	passkeyLoginPurpose    = "passkey_login"
	passkeyPrimaryPurpose  = "passkey_primary"
)

func passkeysEnabled() bool {
	return utils.Env.PasskeysEnabled
}

func webauthnInstance() (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPDisplayName: utils.Env.AppName,
		RPID:          utils.Env.WebauthnRpID,
		RPOrigins:     utils.Env.WebauthnOrigins,
	})
}

// webauthnUser adapts a repository user plus its stored credentials to the
// interface the WebAuthn library expects.
type webauthnUser struct {
	user        repository.User
	credentials []webauthn.Credential
}

func (u webauthnUser) WebAuthnID() []byte {
	id := u.user.ID
	return id[:]
}

func (u webauthnUser) WebAuthnName() string {
	return u.user.Email
}

func (u webauthnUser) WebAuthnDisplayName() string {
	return u.user.Name
}

func (u webauthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.credentials
}

func loadWebauthnCredentials(ctx context.Context, queries *repository.Queries, userID uuid.UUID) ([]webauthn.Credential, []repository.ListUserPasskeysRow, error) {
	rows, err := queries.ListUserPasskeys(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	credentials := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		var credential webauthn.Credential
		if err := json.Unmarshal([]byte(row.Credential), &credential); err != nil {
			continue
		}
		credentials = append(credentials, credential)
	}
	return credentials, rows, nil
}

func webauthnUserFor(ctx context.Context, queries *repository.Queries, user repository.User) (webauthnUser, error) {
	credentials, _, err := loadWebauthnCredentials(ctx, queries, user.ID)
	if err != nil {
		return webauthnUser{}, err
	}
	return webauthnUser{user: user, credentials: credentials}, nil
}

type webauthnCeremonyClaims struct {
	Purpose      string `json:"purpose"`
	UserID       string `json:"userId,omitempty"`
	TokenVersion int64  `json:"tokenVersion,omitempty"`
	Session      string `json:"session"`
	jwt.RegisteredClaims
}

func webauthnCeremonyKey() []byte {
	return deriveTwoFactorKey("webauthn-ceremony")
}

func setCeremonyCookie(w http.ResponseWriter, purpose string, user *repository.User, session *webauthn.SessionData) error {
	encoded, err := json.Marshal(session)
	if err != nil {
		return err
	}
	claims := webauthnCeremonyClaims{
		Purpose: purpose,
		Session: base64.StdEncoding.EncodeToString(encoded),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(webauthnCeremonyDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	if user != nil {
		claims.UserID = user.ID.String()
		claims.TokenVersion = user.TokenVersion
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(webauthnCeremonyKey())
	if err != nil {
		return err
	}
	setAuthCookie(w, webauthnCeremonyCookieName, token, int(webauthnCeremonyDuration.Seconds()))
	return nil
}

func readCeremonyCookie(r *http.Request, purpose string) (*webauthnCeremonyClaims, *webauthn.SessionData, error) {
	token := cookieValue(r, webauthnCeremonyCookieName)
	if token == "" {
		return nil, nil, utils.NewError(http.StatusUnauthorized)
	}
	claims := &webauthnCeremonyClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, utils.NewError(http.StatusUnauthorized)
		}
		return webauthnCeremonyKey(), nil
	})
	if err != nil || !parsed.Valid || claims.Purpose != purpose {
		return nil, nil, utils.NewError(http.StatusUnauthorized)
	}
	raw, err := base64.StdEncoding.DecodeString(claims.Session)
	if err != nil {
		return nil, nil, utils.NewError(http.StatusUnauthorized)
	}
	session := &webauthn.SessionData{}
	if err := json.Unmarshal(raw, session); err != nil {
		return nil, nil, utils.NewError(http.StatusUnauthorized)
	}
	return claims, session, nil
}

func clearCeremonyCookie(w http.ResponseWriter) {
	removeAuthCookie(w, webauthnCeremonyCookieName)
}

func passkeyDenied(r *http.Request) error {
	return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Passkeys are not enabled"))
}

func listPasskeys(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	rows, err := repository.New(pgConn).ListUserPasskeys(r.Context(), userId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(passkeys, i18n.ToLocalStringCtx(r.Context(), "Passkeys fetched successfully")))
	return nil
}

func beginPasskeyRegistration(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	reqBody := contracts.TwoFactorPasswordReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return utils.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}
	wa, err := webauthnInstance()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	adapter, err := webauthnUserFor(r.Context(), queries, user)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	creation, session, err := wa.BeginRegistration(adapter,
		// resident keys make the passkey discoverable for passwordless login
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not start passkey registration"))
	}
	if err := setCeremonyCookie(w, passkeyRegisterPurpose, &user, session); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK, creation)
	return nil
}

func finishPasskeyRegistration(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	claims, session, err := readCeremonyCookie(r, passkeyRegisterPurpose)
	if err != nil {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return utils.NewError(http.StatusUnauthorized)
	}
	// the ceremony cookie alone is not authority: it must belong to the
	// session that is registering the passkey (a shared browser can keep an
	// old cookie for five minutes)
	if userID != utils.UserIDFromContext(r.Context()) {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || user.TokenVersion != claims.TokenVersion {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	adapter, err := webauthnUserFor(r.Context(), queries, user)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	credential, err := wa.CreateCredential(adapter, *session, parsed)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not register passkey"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	credentialJSON, err := json.Marshal(credential)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	name := passkeyName(r.URL.Query().Get("name"))
	if err := queries.CreateUserPasskey(r.Context(), repository.CreateUserPasskeyParams{
		ID:           id,
		UserID:       user.ID,
		CredentialID: credential.ID,
		Credential:   string(credentialJSON),
		Name:         name,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	clearCeremonyCookie(w)

	go utils.LogInfo(add_passkey, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"name": name})
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.AccountPasskey{ID: id, Name: name, CreatedAt: time.Now()}, i18n.ToLocalStringCtx(r.Context(), "Passkey registered")))
	return nil
}

func passkeyName(raw string) string {
	name := []rune(raw)
	if len(name) == 0 {
		return "Passkey"
	}
	if len(name) > 50 {
		name = name[:50]
	}
	return string(name)
}

func deletePasskey(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	reqBody := contracts.DeletePasskeyReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return utils.NewError(http.StatusNotFound)
	}
	if err := checkReauth(r, queries, user, reqBody.Password); err != nil {
		return err
	}
	rows, err := queries.DeleteUserPasskey(r.Context(), repository.DeleteUserPasskeyParams{ID: reqBody.ID, UserID: userId})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return utils.NewError(http.StatusNotFound)
	}

	go utils.LogInfo(remove_passkey, user.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Passkey removed")))
	return nil
}

// beginPasskeyLogin starts a passkey assertion for the 2FA challenge.
func beginPasskeyLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	reqBody := contracts.TwoFactorChallengeReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || !twoFactorChallengeMatches(user, email, tokenVersion) {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	adapter, err := webauthnUserFor(r.Context(), queries, user)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if len(adapter.credentials) == 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "No passkeys registered for this account"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	assertion, session, err := wa.BeginLogin(adapter)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not start passkey login"))
	}
	if err := setCeremonyCookie(w, passkeyLoginPurpose, &user, session); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK, assertion)
	return nil
}

func finishPasskeyLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	claims, session, err := readCeremonyCookie(r, passkeyLoginPurpose)
	if err != nil {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return utils.NewError(http.StatusUnauthorized)
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || user.TokenVersion != claims.TokenVersion {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	adapter, err := webauthnUserFor(r.Context(), queries, user)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	credential, err := wa.ValidateLogin(adapter, *session, parsed)
	if err != nil {
		utils.RecordLoginFailure(user.Email)
		go utils.LogError(passkey_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	// a non-advancing signature counter means the authenticator may be cloned
	if credential.Authenticator.CloneWarning {
		utils.RecordLoginFailure(user.Email)
		go utils.LogError(passkey_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "authenticator clone warning"})
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	if err := updatePasskeyCredential(r, queries, credential); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	clearCeremonyCookie(w)

	if err := startSession(w, r, queries, user); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.RecordLoginSuccess(user.Email)
	go utils.LogInfo(passkey_login, user.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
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

// beginPasskeyPrimaryLogin starts a discoverable assertion: the user is not
// known up front, the authenticator picks the passkey.
func beginPasskeyPrimaryLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	wa, err := webauthnInstance()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	assertion, session, err := wa.BeginDiscoverableLogin()
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Could not start passkey login"))
	}
	if err := setCeremonyCookie(w, passkeyPrimaryPurpose, nil, session); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK, assertion)
	return nil
}

func finishPasskeyPrimaryLogin(w http.ResponseWriter, r *http.Request) error {
	if !passkeysEnabled() {
		return passkeyDenied(r)
	}
	_, session, err := readCeremonyCookie(r, passkeyPrimaryPurpose)
	if err != nil {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired passkey ceremony"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid passkey response"))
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
		return utils.NewError(http.StatusInternalServerError)
	}
	credential, err := wa.ValidateDiscoverableLogin(handler, *session, parsed)
	if err != nil {
		if loggedInUser.Email != "" {
			utils.RecordLoginFailure(loggedInUser.Email)
		}
		go utils.LogError(passkey_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	// a non-advancing signature counter means the authenticator may be cloned
	if credential.Authenticator.CloneWarning {
		utils.RecordLoginFailure(loggedInUser.Email)
		go utils.LogError(passkey_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": "authenticator clone warning"})
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Passkey verification failed"))
	}
	if err := updatePasskeyCredential(r, queries, credential); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	clearCeremonyCookie(w)

	// A user-verified passkey is already multi-factor; without user
	// verification the passkey only proves possession, so 2FA still applies.
	userVerified := parsed.Response.AuthenticatorData.Flags.HasUserVerified()
	if loggedInUser.TwoFactorEnabled && !userVerified {
		challenge, err := generateTwoFactorChallenge(loggedInUser)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		utils.SendJSON(w, http.StatusOK, utils.SendResponse(
			contracts.TwoFactorChallenge{TwoFactorRequired: true, Challenge: challenge},
			i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication required"),
		))
		return nil
	}

	if !loggedInUser.EmailVerified {
		// same gate as password login: a passkey proves identity, not that the
		// account's address is still the verified one
		return utils.NewError(
			http.StatusForbidden,
			i18n.ToLocalStringCtx(r.Context(), "Please verify your email address before logging in. Check your inbox for the verification link."),
		)
	}

	if err := startSession(w, r, queries, loggedInUser); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.RecordLoginSuccess(loggedInUser.Email)
	updateUserLocale(r, queries, &loggedInUser)
	go utils.LogInfo(user_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(toPartialUser(loggedInUser), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}

// publicConfig exposes non-sensitive deployment flags the web app renders.
func publicConfig(w http.ResponseWriter, r *http.Request) error {
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(
		contracts.PublicConfig{
			PasskeysEnabled:    passkeysEnabled(),
			GoogleOauthEnabled: utils.Env.GoogleOauthClientId != "" && utils.Env.GoogleOauthClientSecret != "",
		},
		i18n.ToLocalStringCtx(r.Context(), "Public config fetched successfully"),
	))
	return nil
}
