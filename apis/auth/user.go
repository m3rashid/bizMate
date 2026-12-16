package auth

import (
	"errors"
	"net/http"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func checkAuth(w http.ResponseWriter, r *http.Request) error {
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())

	var user repository.User
	var queries *repository.Queries
	user, ok := getUserFromCache(userId)
	if !ok {
		pgConn, err := utils.GetPostgresDB()
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}

		queries = repository.New(pgConn)
		user, err = queries.GetUserById(r.Context(), userId)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				utils.ExpireTokenCookieHTTP(w)
				return utils.NewError(http.StatusUnauthorized)
			}

			return utils.NewError(http.StatusInternalServerError)
		}
		go addUserToCache(user)
	}

	if user.Locale != i18n.LangFromContext(r.Context()) {
		if queries == nil {
			if pgConn, err := utils.GetPostgresDB(); err == nil {
				queries = repository.New(pgConn)
			}
		}
		if queries != nil {
			updateUserLocale(r, queries, &user)
		}
	}

	sessionId := utils.SessionIDFromContext(r.Context())
	token, err := utils.GenerateJWT(user.ID, user.Email, user.Avatar, utils.TokenVersionFromContext(r.Context()), sessionId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	setTokenCookie(w, token)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.AuthSession{
		User:  toPartialUser(user),
		Token: "Bearer " + token,
	}, i18n.ToLocalStringCtx(r.Context(), "User authenticated successfully")))
	return nil
}

func getUser(w http.ResponseWriter, r *http.Request) error {
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	var user repository.User

	user, ok := getUserFromCache(userId)
	if ok {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User found successfully")))
		return nil
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err = queries.GetUserById(r.Context(), userId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusUnauthorized)
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	go addUserToCache(user)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User found successfully")))
	return nil
}

func credentialsLogin(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.LoginBodyReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			user_login,
			"",
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	// throttles all emails equally so lockouts cannot be used to enumerate accounts
	reqBody.Email = normalizeEmail(reqBody.Email)
	if utils.IsLoginLocked(reqBody.Email) {
		return utils.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserByEmail(r.Context(), reqBody.Email)
	if err != nil {
		// same bcrypt cost as a real check: an unknown email must not answer
		// faster than a wrong password
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(reqBody.Password))
		go utils.LogError(
			user_login,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error(), "email": reqBody.Email},
		)
		// same response as a wrong password: no account enumeration
		utils.RecordLoginFailure(reqBody.Email)
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid credentials"))
	}

	go addUserToCache(user)

	if user.Provider != repository.PROVIDER_CREDENTIALS {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(reqBody.Password))
		go utils.LogError(user_login, user.Email, uuid.Nil, repository.UserObjectType)
		utils.RecordLoginFailure(reqBody.Email)
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid credentials"))
	}

	if !comparePasswords(user.Password, reqBody.Password) {
		go utils.LogError(user_login, user.Email, uuid.Nil, repository.UserObjectType)
		utils.RecordLoginFailure(reqBody.Email)
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid credentials"))
	}

	// only revealed after a correct password, so it cannot be used to enumerate
	if !user.EmailVerified {
		go utils.LogError(
			user_login,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "unverified email"},
		)
		return utils.NewError(
			http.StatusForbidden,
			i18n.ToLocalStringCtx(r.Context(), "Please verify your email address before logging in. Check your inbox for the verification link."),
		)
	}

	if user.TwoFactorEnabled && !isTrustedDevice(r, user) {
		challenge, err := generateTwoFactorChallenge(user)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		utils.SendJSON(w, http.StatusOK, utils.SendResponse(
			contracts.TwoFactorChallenge{TwoFactorRequired: true, Challenge: challenge},
			i18n.ToLocalStringCtx(r.Context(), "Two-factor authentication required"),
		))
		return nil
	}

	if err := startSession(w, r, queries, user); err != nil {
		utils.LogError(
			user_login,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.RecordLoginSuccess(reqBody.Email)
	updateUserLocale(r, queries, &user)
	go utils.LogInfo(user_login, user.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(toPartialUser(user), i18n.ToLocalStringCtx(r.Context(), "User logged in successfully")))
	return nil
}

func credentialsRegister(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.RegisterBodyReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			user_register,
			"",
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	reqBody.Email = normalizeEmail(reqBody.Email)

	if passwordExceedsBcryptLimit(reqBody.Password) {
		return utils.NewError(
			http.StatusBadRequest,
			i18n.ToLocalStringCtx(r.Context(), "Password must be at most 72 characters"),
		)
	}

	// signup needs a working mailer: without a sender the verification email is
	// skipped and the account can never be verified, logged into or recovered
	if utils.Env.MailerEmail == "" {
		go utils.LogError(
			user_register,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": "MAILER_EMAIL is not configured"},
		)
		return utils.NewError(
			http.StatusServiceUnavailable,
			i18n.ToLocalStringCtx(r.Context(), "Registration is unavailable because email is not configured on this server"),
		)
	}

	password, err := hashPassword(reqBody.Password)
	if err != nil {
		go utils.LogError(
			user_register,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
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

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.CreateUser(r.Context(), newUser)
	if err != nil {
		go utils.LogError(
			user_register,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		if isUniqueViolation(err) {
			return sendRegistrationEmailTaken(w, r)
		}
		return utils.NewError(
			http.StatusInternalServerError,
			i18n.ToLocalStringCtx(r.Context(), "User account creation failed"),
		)
	}

	go addUserToCache(user)

	// a password signup has not proven it owns the address yet, so it gets no
	// session: only the verification link sent to the address. Google signups
	// arrive already verified from Google.
	if token, err := generateEmailVerificationToken(user.ID, user.Email, user.Password); err != nil {
		go utils.LogError(
			user_register,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
	} else {
		sendEmailVerification(user, token, user_register)
	}

	go utils.LogInfo(user_register, user.Email, uuid.Nil, repository.UserObjectType)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](
		nil,
		i18n.ToLocalStringCtx(r.Context(), "Account created. Check your email to verify your address before logging in"),
	))
	return nil
}

// sendRegistrationEmailTaken answers a duplicate signup without confirming that
// the email already has an account: a distinct 409 lets anyone enumerate users
// for phishing. The absent session cookie still gives it away; fully closing
// that needs email verification.
func sendRegistrationEmailTaken(w http.ResponseWriter, r *http.Request) error {
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](
		nil,
		i18n.ToLocalStringCtx(r.Context(), "If an account with that email exists, log in or reset your password"),
	))
	return nil
}

func paginateWorkspaceUsers(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	paginationRes := utils.PaginationResponse[contracts.WorkspaceUser]{}
	paginationRes.ParseQueryHTTP(r, 50)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	var search *string
	if value := strings.TrimSpace(r.URL.Query().Get("search")); value != "" {
		search = &value
	}

	queries := repository.New(pgConn)
	users, err := queries.PaginateUsersInWorkspace(r.Context(), repository.PaginateUsersInWorkspaceParams{
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.Page - 1) * paginationRes.Limit,
		Search:      search,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkspaceUsersFromRows(users)
	usersCount, err := queries.GetAllUsersInWorkspaceCount(r.Context(), repository.GetAllUsersInWorkspaceCountParams{
		WorkspaceID: workspaceId,
		Search:      search,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = usersCount
	paginationRes.BuildPaginationResponse()

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(
		paginationRes,
		i18n.ToLocalStringCtx(r.Context(), "Users workspaces fetched successfully"),
	))
	return nil
}

// listWorkspaceMembers returns the distinct members of the workspace for
// pickers. It needs only membership (the middleware), not user read access.
func listWorkspaceMembers(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	members, err := repository.New(pgConn).ListWorkspaceMembers(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.WorkspaceMembersFromRows(members), i18n.ToLocalStringCtx(r.Context(), "Workspace members fetched successfully")))
	return nil
}
