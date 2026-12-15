package auth

import (
	"errors"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func checkAuth(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	var user repository.User
	var queries *repository.Queries
	user, ok := getUserFromCache(userId)
	if !ok {
		pgConn, err := utils.GetPostgresDB()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		queries = repository.New(pgConn)
		user, err = queries.GetUserById(ctx.Context(), userId)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				utils.ExpireTokenCookie(ctx)
				return fiber.NewError(fiber.StatusUnauthorized)
			}

			return fiber.NewError(fiber.StatusInternalServerError)
		}
		go addUserToCache(user)
	}

	if user.Locale != i18n.LangFromCtx(ctx) {
		if queries == nil {
			if pgConn, err := utils.GetPostgresDB(); err == nil {
				queries = repository.New(pgConn)
			}
		}
		if queries != nil {
			updateUserLocale(ctx, queries, &user)
		}
	}

	sessionId := utils.GetSessionIdFromCtx(ctx)
	token, err := utils.GenerateJWT(user.ID, user.Email, user.Avatar, utils.GetUserTokenVersionFromCtx(ctx), sessionId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	setTokenCookie(ctx, token)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.AuthSession{
			User:  toPartialUser(user),
			Token: "Bearer " + token,
		}, i18n.ToLocalString(ctx, "User authenticated successfully")),
	)
}

func getUser(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	var user repository.User

	user, ok := getUserFromCache(userId)
	if ok {
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(toPartialUser(user), i18n.ToLocalString(ctx, "User found successfully")),
		)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err = queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go addUserToCache(user)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(toPartialUser(user), i18n.ToLocalString(ctx, "User found successfully")),
	)
}

func credentialsLogin(ctx *fiber.Ctx) error {
	reqBody := contracts.LoginBodyReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			user_login,
			"",
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	// throttles all emails equally so lockouts cannot be used to enumerate accounts
	reqBody.Email = normalizeEmail(reqBody.Email)
	if utils.IsLoginLocked(reqBody.Email) {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Too many attempts, try again in some time"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserByEmail(ctx.Context(), reqBody.Email)
	if err != nil {
		go utils.LogError(
			user_login,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error(), "email": reqBody.Email},
		)
		// same response as a wrong password: no account enumeration
		utils.RecordLoginFailure(reqBody.Email)
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid credentials"))
	}

	go addUserToCache(user)

	if user.Provider != repository.PROVIDER_CREDENTIALS {
		go utils.LogError(user_login, user.Email, uuid.Nil, repository.UserObjectType)
		utils.RecordLoginFailure(reqBody.Email)
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid credentials"))
	}

	if !comparePasswords(user.Password, reqBody.Password) {
		go utils.LogError(user_login, user.Email, uuid.Nil, repository.UserObjectType)
		utils.RecordLoginFailure(reqBody.Email)
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid credentials"))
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
		return fiber.NewError(
			fiber.StatusForbidden,
			i18n.ToLocalString(ctx, "Please verify your email address before logging in. Check your inbox for the verification link."),
		)
	}

	if user.TwoFactorEnabled && !isTrustedDevice(ctx, user) {
		challenge, err := generateTwoFactorChallenge(user)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(
				contracts.TwoFactorChallenge{TwoFactorRequired: true, Challenge: challenge},
				i18n.ToLocalString(ctx, "Two-factor authentication required"),
			),
		)
	}

	if err := startSession(ctx, queries, user); err != nil {
		utils.LogError(
			user_login,
			user.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	utils.RecordLoginSuccess(reqBody.Email)
	updateUserLocale(ctx, queries, &user)
	go utils.LogInfo(user_login, user.Email, uuid.Nil, repository.UserObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(toPartialUser(user), i18n.ToLocalString(ctx, "User logged in successfully")),
	)
}

func credentialsRegister(ctx *fiber.Ctx) error {
	reqBody := contracts.RegisterBodyReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			user_register,
			"",
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	reqBody.Email = normalizeEmail(reqBody.Email)

	if passwordExceedsBcryptLimit(reqBody.Password) {
		return fiber.NewError(
			fiber.StatusBadRequest,
			i18n.ToLocalString(ctx, "Password must be at most 72 characters"),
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
		return fiber.NewError(
			fiber.StatusServiceUnavailable,
			i18n.ToLocalString(ctx, "Registration is unavailable because email is not configured on this server"),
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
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
		Locale:       i18n.LangFromCtx(ctx),
		// the address is not proven yet: no session until it is verified
		EmailVerified: false,
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.CreateUser(ctx.Context(), newUser)
	if err != nil {
		go utils.LogError(
			user_register,
			reqBody.Email,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		if isUniqueViolation(err) {
			return sendRegistrationEmailTaken(ctx)
		}
		return fiber.NewError(
			fiber.StatusInternalServerError,
			i18n.ToLocalString(ctx, "User account creation failed"),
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
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](
			nil,
			i18n.ToLocalString(ctx, "Account created. Check your email to verify your address before logging in"),
		),
	)
}

// sendRegistrationEmailTaken answers a duplicate signup without confirming that
// the email already has an account: a distinct 409 lets anyone enumerate users
// for phishing. The absent session cookie still gives it away; fully closing
// that needs email verification.
func sendRegistrationEmailTaken(ctx *fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse[any](
			nil,
			i18n.ToLocalString(ctx, "If an account with that email exists, log in or reset your password"),
		),
	)
}

func paginateWorkspaceUsers(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	paginationRes := utils.PaginationResponse[contracts.WorkspaceUser]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	var search *string
	if value := strings.TrimSpace(ctx.Query("search")); value != "" {
		search = &value
	}

	queries := repository.New(pgConn)
	users, err := queries.PaginateUsersInWorkspace(ctx.Context(), repository.PaginateUsersInWorkspaceParams{
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.Page - 1) * paginationRes.Limit,
		Search:      search,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkspaceUsersFromRows(users)
	usersCount, err := queries.GetAllUsersInWorkspaceCount(ctx.Context(), repository.GetAllUsersInWorkspaceCountParams{
		WorkspaceID: workspaceId,
		Search:      search,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.TotalDocs = usersCount
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(
			paginationRes,
			i18n.ToLocalString(ctx, "Users workspaces fetched successfully"),
		),
	)
}

// listWorkspaceMembers returns the distinct members of the workspace for
// pickers. It needs only membership (the middleware), not user read access.
func listWorkspaceMembers(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	members, err := repository.New(pgConn).ListWorkspaceMembers(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.WorkspaceMembersFromRows(members), i18n.ToLocalString(ctx, "Workspace members fetched successfully")),
	)
}
