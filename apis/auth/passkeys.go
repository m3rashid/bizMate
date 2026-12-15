package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/gofiber/fiber/v2"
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

func setCeremonyCookie(ctx *fiber.Ctx, purpose string, user *repository.User, session *webauthn.SessionData) error {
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
	setAuthCookie(ctx, webauthnCeremonyCookieName, token, int(webauthnCeremonyDuration.Seconds()))
	return nil
}

func readCeremonyCookie(ctx *fiber.Ctx, purpose string) (*webauthnCeremonyClaims, *webauthn.SessionData, error) {
	token := ctx.Cookies(webauthnCeremonyCookieName)
	if token == "" {
		return nil, nil, fiber.ErrUnauthorized
	}
	claims := &webauthnCeremonyClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fiber.ErrUnauthorized
		}
		return webauthnCeremonyKey(), nil
	})
	if err != nil || !parsed.Valid || claims.Purpose != purpose {
		return nil, nil, fiber.ErrUnauthorized
	}
	raw, err := base64.StdEncoding.DecodeString(claims.Session)
	if err != nil {
		return nil, nil, fiber.ErrUnauthorized
	}
	session := &webauthn.SessionData{}
	if err := json.Unmarshal(raw, session); err != nil {
		return nil, nil, fiber.ErrUnauthorized
	}
	return claims, session, nil
}

func clearCeremonyCookie(ctx *fiber.Ctx) {
	removeAuthCookie(ctx, webauthnCeremonyCookieName)
}

func passkeyDenied(ctx *fiber.Ctx) error {
	return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Passkeys are not enabled"))
}

type accountPasskey struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

func listPasskeys(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	rows, err := repository.New(pgConn).ListUserPasskeys(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	passkeys := make([]accountPasskey, 0, len(rows))
	for _, row := range rows {
		passkey := accountPasskey{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt.Time}
		if row.LastUsedAt.Valid {
			lastUsed := row.LastUsedAt.Time
			passkey.LastUsedAt = &lastUsed
		}
		passkeys = append(passkeys, passkey)
	}
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(passkeys, i18n.ToLocalString(ctx, "Passkeys fetched successfully")),
	)
}

func beginPasskeyRegistration(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	reqBody := twoFactorPasswordReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if err := checkReauth(ctx, queries, user, reqBody.Password); err != nil {
		return err
	}
	wa, err := webauthnInstance()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	adapter, err := webauthnUserFor(ctx.Context(), queries, user)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	creation, session, err := wa.BeginRegistration(adapter,
		// resident keys make the passkey discoverable for passwordless login
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Could not start passkey registration"))
	}
	if err := setCeremonyCookie(ctx, passkeyRegisterPurpose, &user, session); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.JSON(creation)
}

func finishPasskeyRegistration(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	claims, session, err := readCeremonyCookie(ctx, passkeyRegisterPurpose)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired passkey ceremony"))
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userID)
	if err != nil || user.TokenVersion != claims.TokenVersion {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired passkey ceremony"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	adapter, err := webauthnUserFor(ctx.Context(), queries, user)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(ctx.Body())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid passkey response"))
	}
	credential, err := wa.CreateCredential(adapter, *session, parsed)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Could not register passkey"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	credentialJSON, err := json.Marshal(credential)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	name := passkeyName(ctx.Query("name"))
	if err := queries.CreateUserPasskey(ctx.Context(), repository.CreateUserPasskeyParams{
		ID:           id,
		UserID:       user.ID,
		CredentialID: credential.ID,
		Credential:   string(credentialJSON),
		Name:         name,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	clearCeremonyCookie(ctx)

	go utils.LogInfo(add_passkey, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"name": name})
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(accountPasskey{ID: id, Name: name, CreatedAt: time.Now()}, i18n.ToLocalString(ctx, "Passkey registered")),
	)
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

type deletePasskeyReq struct {
	ID       uuid.UUID `json:"id" validate:"required"`
	Password string    `json:"password"`
}

func deletePasskey(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	reqBody := deletePasskeyReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if err := checkReauth(ctx, queries, user, reqBody.Password); err != nil {
		return err
	}
	rows, err := queries.DeleteUserPasskey(ctx.Context(), repository.DeleteUserPasskeyParams{ID: reqBody.ID, UserID: userId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusNotFound)
	}

	go utils.LogInfo(remove_passkey, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Passkey removed")),
	)
}

// beginPasskeyLogin starts a passkey assertion for the 2FA challenge.
func beginPasskeyLogin(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	reqBody := twoFactorChallengeReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || !twoFactorChallengeMatches(user, email, tokenVersion) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
	}
	adapter, err := webauthnUserFor(ctx.Context(), queries, user)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if len(adapter.credentials) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "No passkeys registered for this account"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	assertion, session, err := wa.BeginLogin(adapter)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Could not start passkey login"))
	}
	if err := setCeremonyCookie(ctx, passkeyLoginPurpose, &user, session); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.JSON(assertion)
}

func finishPasskeyLogin(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	claims, session, err := readCeremonyCookie(ctx, passkeyLoginPurpose)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired passkey ceremony"))
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || user.TokenVersion != claims.TokenVersion {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired passkey ceremony"))
	}
	adapter, err := webauthnUserFor(ctx.Context(), queries, user)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(ctx.Body())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid passkey response"))
	}
	wa, err := webauthnInstance()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	credential, err := wa.ValidateLogin(adapter, *session, parsed)
	if err != nil {
		utils.RecordLoginFailure(user.Email)
		go utils.LogError(passkey_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Passkey verification failed"))
	}
	if err := updatePasskeyCredential(ctx, queries, credential); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	clearCeremonyCookie(ctx)

	if err := startSession(ctx, queries, user); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	utils.RecordLoginSuccess(user.Email)
	go utils.LogInfo(passkey_login, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(toPartialUser(user), i18n.ToLocalString(ctx, "User logged in successfully")),
	)
}

func updatePasskeyCredential(ctx *fiber.Ctx, queries *repository.Queries, credential *webauthn.Credential) error {
	encoded, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	return queries.UpdateUserPasskeyCredential(ctx.Context(), repository.UpdateUserPasskeyCredentialParams{
		CredentialID: credential.ID,
		Credential:   string(encoded),
	})
}

// beginPasskeyPrimaryLogin starts a discoverable assertion: the user is not
// known up front, the authenticator picks the passkey.
func beginPasskeyPrimaryLogin(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	wa, err := webauthnInstance()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	assertion, session, err := wa.BeginDiscoverableLogin()
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Could not start passkey login"))
	}
	if err := setCeremonyCookie(ctx, passkeyPrimaryPurpose, nil, session); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.JSON(assertion)
}

func finishPasskeyPrimaryLogin(ctx *fiber.Ctx) error {
	if !passkeysEnabled() {
		return passkeyDenied(ctx)
	}
	_, session, err := readCeremonyCookie(ctx, passkeyPrimaryPurpose)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired passkey ceremony"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	parsed, err := protocol.ParseCredentialRequestResponseBytes(ctx.Body())
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid passkey response"))
	}

	var loggedInUser repository.User
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		userID, err := uuid.FromBytes(userHandle)
		if err != nil {
			return nil, err
		}
		user, err := queries.GetUserById(ctx.Context(), userID)
		if err != nil {
			return nil, err
		}
		adapter, err := webauthnUserFor(ctx.Context(), queries, user)
		if err != nil {
			return nil, err
		}
		loggedInUser = user
		return adapter, nil
	}

	wa, err := webauthnInstance()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	credential, err := wa.ValidateDiscoverableLogin(handler, *session, parsed)
	if err != nil {
		if loggedInUser.Email != "" {
			utils.RecordLoginFailure(loggedInUser.Email)
		}
		go utils.LogError(passkey_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Passkey verification failed"))
	}
	if err := updatePasskeyCredential(ctx, queries, credential); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	clearCeremonyCookie(ctx)

	// A user-verified passkey is already multi-factor; without user
	// verification the passkey only proves possession, so 2FA still applies.
	userVerified := parsed.Response.AuthenticatorData.Flags.HasUserVerified()
	if loggedInUser.TwoFactorEnabled && !userVerified {
		challenge, err := generateTwoFactorChallenge(loggedInUser)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(
				fiber.Map{"twoFactorRequired": true, "challenge": challenge},
				i18n.ToLocalString(ctx, "Two-factor authentication required"),
			),
		)
	}

	if err := startSession(ctx, queries, loggedInUser); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	utils.RecordLoginSuccess(loggedInUser.Email)
	updateUserLocale(ctx, queries, &loggedInUser)
	go utils.LogInfo(user_login, loggedInUser.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(toPartialUser(loggedInUser), i18n.ToLocalString(ctx, "User logged in successfully")),
	)
}

// publicConfig exposes non-sensitive deployment flags the web app renders.
func publicConfig(ctx *fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(
			contracts.PublicConfig{
				PasskeysEnabled:    passkeysEnabled(),
				GoogleOauthEnabled: utils.Env.GoogleOauthClientId != "" && utils.Env.GoogleOauthClientSecret != "",
			},
			i18n.ToLocalString(ctx, "Public config fetched successfully"),
		),
	)
}
