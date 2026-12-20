package auth

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/invites"
	"bizMate/internal/services/roles"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func acceptOrRejectWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.AcceptOrRejectWorkspaceInviteReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(user_login, userEmail, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.InviteID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "invite_id is required"))
	}
	if *reqBody.Accepted && strings.TrimSpace(reqBody.Token) == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invite token is required"))
	}

	if err := invites.AcceptOrReject(r.Context(), httpx.QueriesFromContext(r.Context()), userId, reqBody.InviteID, reqBody.Token, *reqBody.Accepted); err != nil {
		switch {
		case errors.Is(err, invites.ErrInviteeEmailUnverified):
			return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Please verify your email address first"))
		case errors.Is(err, invites.ErrInviteEmailMismatch):
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		case errors.Is(err, invites.ErrInviteTokenInvalid):
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite link is invalid or has expired"))
		case errors.Is(err, invites.ErrInviteRoleNotGrantable):
			return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You can only grant permissions you hold yourself"))
		case errors.Is(err, invites.ErrInviteNotFound):
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}
		go jobs.LogErrorFor(user_login, userEmail, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](
		nil,
		shared.Ternary(
			*reqBody.Accepted,
			i18n.ToLocalStringCtx(r.Context(), "Invite accepted successfully"),
			i18n.ToLocalStringCtx(r.Context(), "Invite rejected successfully"),
		),
	))
	return nil
}

func sendWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.SendWorkspaceInviteReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(send_workspace_invite, userEmail, workspaceId, repository.WorkspaceInviteObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	reqBody.Email = shared.NormalizeEmail(reqBody.Email)

	queries := httpx.QueriesFromContext(r.Context())

	if _, err := invites.Create(r.Context(), queries, workspaceId, userId, reqBody.Email); err != nil {
		if errors.Is(err, roles.ErrInviteRoleNotGrantable) {
			return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You can only grant permissions you hold yourself"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(
		send_workspace_invite,
		userEmail,
		workspaceId,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"email": reqBody.Email},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Invite sent successfully")))
	return nil
}

func revokeWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	reqBody := contracts.RevokeWorkspaceInviteReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(revoke_workspace_invite, userEmail, workspaceId, repository.WorkspaceInviteObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.InviteID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "invite_id is required"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	rowsAffected, err := queries.DeleteWorkspaceInvite(r.Context(), repository.DeleteWorkspaceInviteParams{
		ID:          reqBody.InviteID,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		go jobs.LogErrorFor(revoke_workspace_invite, userEmail, workspaceId, repository.WorkspaceInviteObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rowsAffected == 0 {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
	}

	go jobs.LogInfo(
		revoke_workspace_invite,
		userEmail,
		workspaceId,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"invite_id": reqBody.InviteID.String()},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Invite revoked successfully")))
	return nil
}

func resendWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.ResendWorkspaceInviteReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	queries := httpx.QueriesFromContext(r.Context())
	invite, err := queries.GetInviteById(r.Context(), reqBody.InviteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	// only the invited address may trigger a resend, and a miss looks like any unknown invite so ids cannot be probed.
	if !strings.EqualFold(invite.Email, shared.NormalizeEmail(userEmail)) {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
	}

	genericMessage := i18n.ToLocalStringCtx(r.Context(), "If the invitation still exists, a new invitation email has been sent")
	if !authn.AllowInviteEmail(invite.Email) {
		httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
		return nil
	}

	if err := invites.Resend(r.Context(), queries, invite); err != nil {
		go jobs.LogErrorFor(resend_workspace_invite, userEmail, invite.WorkspaceID, repository.WorkspaceInviteObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(
		resend_workspace_invite,
		userEmail,
		invite.WorkspaceID,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"invite_id": invite.ID.String()},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, genericMessage))
	return nil
}

func getWorkspaceInvitesForWorkspace(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	invites, err := httpx.QueriesFromContext(r.Context()).GetWorkspaceInvitesByWorkspaceId(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	records := make([]contracts.WorkspaceInviteRecord, 0, len(invites))
	for _, invite := range invites {
		records = append(records, contracts.WorkspaceInviteRecordFromModel(invite))
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
		records,
		i18n.ToLocalStringCtx(r.Context(), "Workspace invites fetched successfully"),
	))
	return nil
}

func getWorkspaceInvites(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	if user.ID == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	invites, err := queries.GetWorkspaceInviteByEmail(r.Context(), user.Email)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pending := make([]contracts.WorkspaceInvite, 0, len(invites))
	for _, invite := range invites {
		pending = append(pending, contracts.WorkspaceInviteFromRow(invite))
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(
		pending,
		i18n.ToLocalStringCtx(r.Context(), "Workspace invites fetched successfully"),
	))
	return nil
}
