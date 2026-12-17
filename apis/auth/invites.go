package auth

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/services/invites"
	"bizMate/services/roles"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"
	"bizMate/shared"
	"bizMate/workflow"
	"context"
	"errors"
	"fmt"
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)

	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		go jobs.LogErrorFor(user_login, userEmail, uuid.Nil, repository.UserObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	if user.ID == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	// login already requires a verified address; the invite path re-checks so an unverified account can never consume one.
	if !user.EmailVerified {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Please verify your email address first"))
	}

	if *reqBody.Accepted {
		tx, err := pgConn.Begin(r.Context())
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		txQueries := queries.WithTx(tx)

		invite, err := txQueries.GetInviteById(r.Context(), reqBody.InviteID)
		if err != nil {
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusInternalServerError)
		}

		// single-use, addressed to one email: invites are consumed by deletion, so no status check is needed
		if !strings.EqualFold(invite.Email, user.Email) {
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}

		if err := verifyWorkspaceInviteToken(reqBody.Token, invite); err != nil {
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite link is invalid or has expired"))
		}

		if err := txQueries.AddUserToWorkspace(r.Context(), repository.AddUserToWorkspaceParams{
			UserID:      userId,
			WorkspaceID: invite.WorkspaceID,
		}); err != nil {
			fmt.Println("error adding user to workspace", err)
			go jobs.LogErrorFor(accept_workspace_invite, userEmail, uuid.Nil, repository.WorkspaceInviteObjectType, err)
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusInternalServerError)
		}

		// accepting an invite must also grant a role, or the new member lands in the workspace with no permissions.
		if err := roles.AssignDefaultMemberRole(r.Context(), txQueries, invite, userId); err != nil {
			go jobs.LogErrorFor(accept_workspace_invite, userEmail, uuid.Nil, repository.WorkspaceInviteObjectType, err, repository.LogData{"invite_id": invite.ID.String()})
			tx.Rollback(r.Context())
			if errors.Is(err, roles.ErrInviteRoleNotGrantable) {
				return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You can only grant permissions you hold yourself"))
			}
			return httpx.NewError(http.StatusInternalServerError)
		}

		rowsAffected, err := txQueries.DeleteWorkspaceInvite(r.Context(), repository.DeleteWorkspaceInviteParams{
			ID:          reqBody.InviteID,
			WorkspaceID: invite.WorkspaceID,
		})
		if err != nil {
			go jobs.LogErrorFor(accept_workspace_invite, userEmail, uuid.Nil, repository.WorkspaceInviteObjectType, err)
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusInternalServerError)
		}
		if rowsAffected == 0 {
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}

		if err := tx.Commit(r.Context()); err != nil {
			go jobs.LogErrorFor(accept_workspace_invite, userEmail, uuid.Nil, repository.WorkspaceInviteObjectType, err)
			tx.Rollback(r.Context())
			return httpx.NewError(http.StatusInternalServerError)
		}

		go jobs.LogInfo(
			accept_workspace_invite,
			userEmail, uuid.Nil,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"invite_id": reqBody.InviteID.String()},
		)
		go sendInviteStatusUpdateToCreator(queries, invite, user.Name, true)
		go workflow.Dispatch(context.Background(), invite.WorkspaceID, workflow.TriggerInviteAccepted, repository.WorkflowTriggerConfig{
			"invite_id":     invite.ID.String(),
			"email":         user.Email,
			"user_id":       user.ID.String(),
			"invited_by_id": invite.CreatedByID.String(),
			"workspace_id":  invite.WorkspaceID.String(),
		}, "invite_accepted:"+invite.ID.String())
		go workflow.Dispatch(context.Background(), invite.WorkspaceID, workflow.TriggerUserJoined, repository.WorkflowTriggerConfig{
			"user_id":      user.ID.String(),
			"email":        user.Email,
			"name":         user.Name,
			"workspace_id": invite.WorkspaceID.String(),
		}, "user_joined:"+invite.ID.String())
	} else {
		invite, err := queries.GetInviteById(r.Context(), reqBody.InviteID)
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		// only the invited email may consume an invite
		if !strings.EqualFold(invite.Email, user.Email) {
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}
		rowsAffected, err := queries.DeleteWorkspaceInvite(r.Context(), repository.DeleteWorkspaceInviteParams{
			ID:          reqBody.InviteID,
			WorkspaceID: invite.WorkspaceID,
		})
		if err != nil {
			go jobs.LogErrorFor(reject_workspace_invite, userEmail, uuid.Nil, repository.WorkspaceInviteObjectType, err)
			return httpx.NewError(http.StatusInternalServerError)
		}
		if rowsAffected == 0 {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}

		go jobs.LogInfo(
			reject_workspace_invite,
			userEmail,
			uuid.Nil,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"invite_id": reqBody.InviteID.String(), "email": userEmail},
		)
		go sendInviteStatusUpdateToCreator(queries, invite, user.Name, false)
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

// sendInviteStatusUpdateToCreator notifies the creator of accept/reject; best-effort, failures are logged, never fatal.
func sendInviteStatusUpdateToCreator(queries *repository.Queries, invite repository.WorkspaceInvite, inviteeName string, accepted bool) {
	ctx := context.Background()
	creator, err := queries.GetUserById(ctx, invite.CreatedByID)
	if err != nil {
		jobs.LogError(accept_workspace_invite, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
		return
	}
	workspace, err := queries.GetWorkspaceById(ctx, invite.WorkspaceID)
	if err != nil {
		jobs.LogError(accept_workspace_invite, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
		return
	}
	if err := mailer.Enqueue(ctx, queries, mailer.EmailWorkspaceInvitationStatusUpdateToAdmin(
		creator.Locale, creator.Email, inviteeName, creator.Name, workspace.Name, accepted,
	)); err != nil {
		jobs.LogError(accept_workspace_invite, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
	}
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
	reqBody.Email = normalizeEmail(reqBody.Email)

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	invite, err := queries.GetInviteById(r.Context(), reqBody.InviteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	// only the invited address may trigger a resend, and a miss looks like any unknown invite so ids cannot be probed.
	if !strings.EqualFold(invite.Email, normalizeEmail(userEmail)) {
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	invites, err := repository.New(pgConn).GetWorkspaceInvitesByWorkspaceId(r.Context(), workspaceId)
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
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
