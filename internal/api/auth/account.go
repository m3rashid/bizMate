package auth

import (
	"errors"
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/accounts"
	"bizMate/internal/services/usertokens"

	"github.com/google/uuid"
)

const (
	update_profile            = "update_profile"
	change_password           = "change_password"
	change_email              = "change_email"
	delete_account            = "delete_account"
	revoke_session            = "revoke_session"
	setup_2fa                 = "setup_2fa"
	enable_2fa                = "enable_2fa"
	disable_2fa               = "disable_2fa"
	regenerate_recovery_codes = "regenerate_recovery_codes"
	two_factor_login          = "two_factor_login"
)

func toAccountUser(user repository.User) contracts.AccountUser {
	return contracts.AccountUser{
		ID:               user.ID,
		Name:             user.Name,
		Email:            user.Email,
		Phone:            user.Phone,
		Avatar:           user.Avatar,
		Locale:           user.Locale,
		Provider:         user.Provider,
		TwoFactorEnabled: user.TwoFactorEnabled,
	}
}

func getAccount(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}

	account := toAccountUser(user)
	account.PasskeysEnabled = env.Env.PasskeysEnabled
	if user.TwoFactorEnabled {
		if remaining, err := queries.CountUnusedRecoveryCodes(r.Context(), userId); err == nil {
			account.RecoveryCodesRemaining = remaining
		}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(account, i18n.ToLocalStringCtx(r.Context(), "Account fetched successfully")))
	return nil
}

func updateAccountProfile(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.UpdateAccountProfileReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := accounts.UpdateProfile(r.Context(), queries, userId, reqBody.Name, reqBody.Phone, reqBody.Avatar, i18n.MatchLang(reqBody.Locale))
	if err != nil {
		go jobs.LogError(update_profile, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go addUserToCache(user)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(toAccountUser(user), i18n.ToLocalStringCtx(r.Context(), "Profile updated successfully")))
	return nil
}

func changePassword(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.ChangePasswordReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if accounts.ExceedsBcryptLimit(reqBody.NewPassword) {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Password must be at most 72 characters"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	updated, err := accounts.ChangePassword(r.Context(), queries, userId, reqBody.CurrentPassword, reqBody.NewPassword, authn.SessionIDFromContext(r.Context()))
	if err != nil {
		switch {
		case errors.Is(err, accounts.ErrNoPassword):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This account does not use a password"))
		case errors.Is(err, accounts.ErrCurrentPassword):
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Current password is incorrect"))
		case errors.Is(err, accounts.ErrPasswordChanged):
			return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "Password changed meanwhile, try again"))
		case errors.Is(err, accounts.ErrUserNotFound):
			return httpx.NewError(http.StatusNotFound)
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	go addUserToCache(updated)
	token, err := authn.GenerateJWT(updated.ID, updated.Email, updated.Avatar, updated.TokenVersion, authn.SessionIDFromContext(r.Context()))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	setTokenCookie(w, token)

	go jobs.LogInfo(change_password, userEmail, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Password changed successfully")))
	return nil
}

func changeEmail(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.ChangeEmailReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	updated, err := accounts.ChangeEmail(r.Context(), queries, userId, reqBody.Password, shared.NormalizeEmail(reqBody.Email))
	if err != nil {
		switch {
		case errors.Is(err, accounts.ErrNoPassword):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This account does not use a password"))
		case errors.Is(err, accounts.ErrWrongPassword):
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Password is incorrect"))
		case errors.Is(err, accounts.ErrSameEmail):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This is already your email address"))
		case errors.Is(err, accounts.ErrEmailInUse):
			return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "That email address is already in use"))
		case errors.Is(err, accounts.ErrPasswordChanged):
			return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "Password changed meanwhile, try again"))
		case errors.Is(err, accounts.ErrUserNotFound):
			return httpx.NewError(http.StatusNotFound)
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	removeCookie(w)

	// the new address has not been proven: it must verify before the account can log in again
	go addUserToCache(updated)
	if token, err := usertokens.GenerateEmailVerification(updated.ID, updated.Email, updated.Password); err == nil {
		sendEmailVerification(queries, updated, token, change_email)
	}

	go jobs.LogInfo(change_email, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"new_email": updated.Email})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Check your new inbox to verify the address, then log in again")))
	return nil
}

func deleteAccount(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.DeleteAccountReq{}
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

	if err := accounts.DeleteAccount(r.Context(), queries, userId); err != nil {
		if errors.Is(err, accounts.ErrOwnsWorkspaces) {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Transfer or delete the workspaces you own first"))
		}
		go jobs.LogError(delete_account, userEmail, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	removeCookie(w)
	go jobs.LogInfo(delete_account, userEmail, uuid.Nil, repository.UserObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Account deleted")))
	return nil
}

func getAccountSessions(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	sessions, err := accounts.ListSessions(r.Context(), httpx.QueriesFromContext(r.Context()), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	currentSessionId := authn.SessionIDFromContext(r.Context())
	result := make([]contracts.AccountSession, len(sessions))
	for i, session := range sessions {
		result[i] = contracts.AccountSession{
			ID:         session.ID,
			UserAgent:  session.UserAgent,
			IP:         session.Ip,
			CreatedAt:  session.CreatedAt.Time,
			LastSeenAt: session.LastSeenAt.Time,
			Current:    session.ID == currentSessionId,
		}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(result, i18n.ToLocalStringCtx(r.Context(), "Sessions fetched successfully")))
	return nil
}

func revokeAccountSession(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	reqBody := contracts.RevokeSessionReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	revoked, err := accounts.RevokeSession(r.Context(), httpx.QueriesFromContext(r.Context()), userId, reqBody.SessionId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !revoked {
		return httpx.NewError(http.StatusNotFound)
	}

	if reqBody.SessionId == authn.SessionIDFromContext(r.Context()) {
		removeCookie(w)
	}

	go jobs.LogInfo(revoke_session, authn.UserEmailFromContext(r.Context()), uuid.Nil, repository.UserObjectType, repository.LogData{"session_id": reqBody.SessionId.String()})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Session revoked")))
	return nil
}
