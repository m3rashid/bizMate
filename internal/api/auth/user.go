package auth

import (
	"errors"
	"net/http"
	"strings"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/usertokens"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func checkAuth(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	var user repository.User
	var queries *repository.Queries
	user, ok := getUserFromCache(userId)
	if !ok {
		queries = httpx.QueriesFromContext(r.Context())
		var err error
		user, err = queries.GetUserById(r.Context(), userId)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				authn.ExpireTokenCookieHTTP(w)
				return httpx.NewError(http.StatusUnauthorized)
			}

			return httpx.NewError(http.StatusInternalServerError)
		}
		go addUserToCache(user)
	}

	if user.Locale != i18n.LangFromContext(r.Context()) {
		if queries == nil {
			// locale refresh is best-effort: an unavailable database must not fail an otherwise valid session
			queries, _ = httpx.QueriesFromContextErr(r.Context())
		}
		if queries != nil {
			updateUserLocale(r, queries, &user)
		}
	}

	sessionId := authn.SessionIDFromContext(r.Context())
	token, err := authn.GenerateJWT(user.ID, user.Email, user.Avatar, authn.TokenVersionFromContext(r.Context()), sessionId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	setTokenCookie(w, token)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.AuthSession{
		User:  toPartialUser(user),
		Token: "Bearer " + token,
	}, i18n.ToLocalStringCtx(r.Context(), "User authenticated successfully")))
	return nil
}

func getUser(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	var user repository.User
	var err error

	user, ok := getUserFromCache(userId)
	if ok {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User found successfully")))
		return nil
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err = queries.GetUserById(r.Context(), userId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusUnauthorized)
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	go addUserToCache(user)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User found successfully")))
	return nil
}

func credentialsLogin(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.LoginBodyReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(user_login, "", uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	// throttles all emails equally so lockouts cannot be used to enumerate accounts
	reqBody.Email = shared.NormalizeEmail(reqBody.Email)
	if authn.IsLoginLocked(reqBody.Email) {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserByEmail(r.Context(), reqBody.Email)
	if err != nil {
		// same bcrypt cost as a real check: an unknown email must not answer faster than a wrong password
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(reqBody.Password))
		go jobs.LogErrorFor(user_login, reqBody.Email, uuid.Nil, repository.UserObjectType, err, repository.LogData{"email": reqBody.Email})
		// same response as a wrong password: no account enumeration
		authn.RecordLoginFailure(reqBody.Email)
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid credentials"))
	}

	go addUserToCache(user)

	if user.Provider != repository.PROVIDER_CREDENTIALS {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(reqBody.Password))
		go jobs.LogError(user_login, user.Email, uuid.Nil, repository.UserObjectType)
		authn.RecordLoginFailure(reqBody.Email)
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid credentials"))
	}

	if !comparePasswords(user.Password, reqBody.Password) {
		go jobs.LogError(user_login, user.Email, uuid.Nil, repository.UserObjectType)
		authn.RecordLoginFailure(reqBody.Email)
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid credentials"))
	}

	// only revealed after a correct password, so it cannot be used to enumerate
	if !user.EmailVerified {
		go jobs.LogError(
			user_login,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "unverified email"},
		)
		return httpx.NewError(
			http.StatusForbidden,
			i18n.ToLocalStringCtx(r.Context(), "Please verify your email address before logging in. Check your inbox for the verification link."),
		)
	}

	if user.TwoFactorEnabled && !isTrustedDevice(r, user) {
		challenge, err := generateTwoFactorChallenge(user)
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
			contracts.TwoFactorChallenge{TwoFactorRequired: true, Challenge: challenge},
			i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication required"),
		))
		return nil
	}

	if err := startSession(w, r, queries, user); err != nil {
		jobs.LogErrorFor(user_login, user.Email, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}
	authn.RecordLoginSuccess(reqBody.Email)
	updateUserLocale(r, queries, &user)
	go jobs.LogInfo(user_login, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}

func credentialsRegister(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.RegisterBodyReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(user_register, "", uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	reqBody.Email = shared.NormalizeEmail(reqBody.Email)

	if passwordExceedsBcryptLimit(reqBody.Password) {
		return httpx.NewError(
			http.StatusBadRequest,
			i18n.ToLocalStringCtx(r.Context(), "Password must be at most 72 characters"),
		)
	}

	// signup needs a working mailer: without a sender the verification email is skipped and the account is unrecoverable.
	if env.Env.MailerEmail == "" {
		go jobs.LogError(
			user_register,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "MAILER_EMAIL is not configured"},
		)
		return httpx.NewError(
			http.StatusServiceUnavailable,
			i18n.ToLocalStringCtx(r.Context(), "Registration is unavailable because email is not configured on this server"),
		)
	}

	password, err := hashPassword(reqBody.Password)
	if err != nil {
		go jobs.LogErrorFor(user_register, reqBody.Email, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	newUser := repository.CreateUserParams{
		Name:         reqBody.Name,
		Email:        reqBody.Email,
		Password:     password,
		Provider:     repository.PROVIDER_CREDENTIALS,
		Phone:        reqBody.Phone,
		ID:           id,
		Avatar:       "",
		RefreshToken: "",
		Locale:       i18n.LangFromContext(r.Context()),
		// the address is not proven yet: no session until it is verified
		EmailVerified: false,
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.CreateUser(r.Context(), newUser)
	if err != nil {
		go jobs.LogErrorFor(user_register, reqBody.Email, uuid.Nil, repository.UserObjectType, err)
		if dbx.IsUniqueViolation(err) {
			return sendRegistrationEmailTaken(w, r)
		}
		return httpx.NewError(
			http.StatusInternalServerError,
			i18n.ToLocalStringCtx(r.Context(), "User account creation failed"),
		)
	}

	go addUserToCache(user)

	// a password signup has not proven the address: no session, only the verification link; Google arrivals are already verified.
	if token, err := usertokens.GenerateEmailVerification(user.ID, user.Email, user.Password); err != nil {
		go jobs.LogErrorFor(user_register, user.Email, uuid.Nil, repository.UserObjectType, err)
	} else {
		sendEmailVerification(queries, user, token, user_register)
	}

	go jobs.LogInfo(user_register, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](
		nil,
		i18n.ToLocalStringCtx(r.Context(), "Account created. Check your email to verify your address before logging in"),
	))
	return nil
}

// sendRegistrationEmailTaken hides duplicate signups: a distinct 409 enables user enumeration for phishing.
func sendRegistrationEmailTaken(w http.ResponseWriter, r *http.Request) error {
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](
		nil,
		i18n.ToLocalStringCtx(r.Context(), "If an account with that email exists, log in or reset your password"),
	))
	return nil
}

func paginateWorkspaceUsers(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())

	paginationRes := httpx.PaginationResponse[contracts.WorkspaceUser]{}
	paginationRes.ParseQueryHTTP(r, 50)

	var search *string
	if value := strings.TrimSpace(r.URL.Query().Get("search")); value != "" {
		search = &value
	}

	queries := httpx.QueriesFromContext(r.Context())
	users, err := queries.PaginateUsersInWorkspace(r.Context(), repository.PaginateUsersInWorkspaceParams{
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.Page - 1) * paginationRes.Limit,
		Search:      search,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkspaceUsersFromRows(users)
	usersCount, err := queries.GetAllUsersInWorkspaceCount(r.Context(), repository.GetAllUsersInWorkspaceCountParams{
		WorkspaceID: workspaceId,
		Search:      search,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = usersCount
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
		paginationRes,
		i18n.ToLocalStringCtx(r.Context(), "Users workspaces fetched successfully"),
	))
	return nil
}

// listWorkspaceMembers returns distinct workspace members for pickers; needs only membership, not user read access.
func listWorkspaceMembers(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())

	members, err := httpx.QueriesFromContext(r.Context()).ListWorkspaceMembers(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkspaceMembersFromRows(members), i18n.ToLocalStringCtx(r.Context(), "Workspace members fetched successfully")))
	return nil
}

func twoFactorLogin(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.TwoFactorLoginReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	if authn.IsLoginLocked(email) {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !user.TwoFactorEnabled {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication is not enabled"))
	}
	if !twoFactorChallengeMatches(user, email, tokenVersion) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}

	if !verifyTwoFactor(r.Context(), queries, user, reqBody.Code) && !verifyEmailOtp(r, queries, user, reqBody.Code) {
		authn.RecordLoginFailure(email)
		go jobs.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType)
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid two-factor code"))
	}

	if reqBody.RememberDevice {
		// a trusted device is a convenience, never a reason to fail the login
		if token, err := generateTrustedDeviceToken(user); err == nil {
			setTrustedDeviceCookie(w, token)
		}
	}

	if err := startSession(w, r, queries, user); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	authn.RecordLoginSuccess(user.Email)
	updateUserLocale(r, queries, &user)
	go jobs.LogInfo(user_login, user.Email, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}
