package auth

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/services/invites"
	"bizMate/services/roles"
	"bizMate/utils"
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
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	if userId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.AcceptOrRejectWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			user_login,
			userEmail,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.InviteID == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "invite_id is required"))
	}

	if *reqBody.Accepted && strings.TrimSpace(reqBody.Token) == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invite token is required"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)

	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		go utils.LogError(
			user_login,
			userEmail,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	if user.ID == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	// login already requires a verified address; keep the invariant local to the
	// invite path so an unverified account can never consume an invite
	if !user.EmailVerified {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Please verify your email address first"))
	}

	if *reqBody.Accepted {
		tx, err := pgConn.Begin(r.Context())
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		txQueries := queries.WithTx(tx)

		invite, err := txQueries.GetInviteById(r.Context(), reqBody.InviteID)
		if err != nil {
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusInternalServerError)
		}

		// single-use, addressed to one email: invites are consumed by deletion, so no status check is needed
		if !strings.EqualFold(invite.Email, user.Email) {
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}

		if err := verifyWorkspaceInviteToken(reqBody.Token, invite); err != nil {
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite link is invalid or has expired"))
		}

		if err := txQueries.AddUserToWorkspace(r.Context(), repository.AddUserToWorkspaceParams{
			UserID:      userId,
			WorkspaceID: invite.WorkspaceID,
		}); err != nil {
			fmt.Println("error adding user to workspace", err)
			go utils.LogError(
				accept_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error()},
			)
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusInternalServerError)
		}

		// accepting an invite must also grant a role, otherwise the new member
		// lands in the workspace with no permissions at all
		if err := assignDefaultMemberRole(r.Context(), txQueries, invite, userId); err != nil {
			go utils.LogError(
				accept_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error(), "invite_id": invite.ID.String()},
			)
			tx.Rollback(r.Context())
			if errors.Is(err, errInviteRoleNotGrantable) {
				return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You can only grant permissions you hold yourself"))
			}
			return utils.NewError(http.StatusInternalServerError)
		}

		rowsAffected, err := txQueries.DeleteWorkspaceInvite(r.Context(), repository.DeleteWorkspaceInviteParams{
			ID:          reqBody.InviteID,
			WorkspaceID: invite.WorkspaceID,
		})
		if err != nil {
			go utils.LogError(
				accept_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error()},
			)
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusInternalServerError)
		}
		if rowsAffected == 0 {
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}

		if err := tx.Commit(r.Context()); err != nil {
			go utils.LogError(
				accept_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error()},
			)
			tx.Rollback(r.Context())
			return utils.NewError(http.StatusInternalServerError)
		}

		go utils.LogInfo(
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
			return utils.NewError(http.StatusInternalServerError)
		}
		// only the invited email may consume an invite
		if !strings.EqualFold(invite.Email, user.Email) {
			return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}
		rowsAffected, err := queries.DeleteWorkspaceInvite(r.Context(), repository.DeleteWorkspaceInviteParams{
			ID:          reqBody.InviteID,
			WorkspaceID: invite.WorkspaceID,
		})
		if err != nil {
			go utils.LogError(
				reject_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error()},
			)
			return utils.NewError(http.StatusInternalServerError)
		}
		if rowsAffected == 0 {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}

		go utils.LogInfo(
			reject_workspace_invite,
			userEmail,
			uuid.Nil,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"invite_id": reqBody.InviteID.String(), "email": userEmail},
		)
		go sendInviteStatusUpdateToCreator(queries, invite, user.Name, false)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](
		nil,
		utils.Ternary(
			*reqBody.Accepted,
			i18n.ToLocalStringCtx(r.Context(), "Invite accepted successfully"),
			i18n.ToLocalStringCtx(r.Context(), "Invite rejected successfully"),
		),
	))
	return nil
}

// sendInviteStatusUpdateToCreator tells the invite's creator their invite was
// accepted or rejected; best-effort — failures are logged, never fatal.
func sendInviteStatusUpdateToCreator(queries *repository.Queries, invite repository.WorkspaceInvite, inviteeName string, accepted bool) {
	ctx := context.Background()
	creator, err := queries.GetUserById(ctx, invite.CreatedByID)
	if err != nil {
		utils.LogError(accept_workspace_invite, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
		return
	}
	workspace, err := queries.GetWorkspaceById(ctx, invite.WorkspaceID)
	if err != nil {
		utils.LogError(accept_workspace_invite, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
		return
	}
	if err := mailer.Enqueue(ctx, queries, mailer.EmailWorkspaceInvitationStatusUpdateToAdmin(
		creator.Locale, creator.Email, inviteeName, creator.Name, workspace.Name, accepted,
	)); err != nil {
		utils.LogError(accept_workspace_invite, invite.Email, invite.WorkspaceID, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
	}
}

func sendWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.SendWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			send_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	reqBody.Email = normalizeEmail(reqBody.Email)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	if _, err := invites.Create(r.Context(), queries, workspaceId, userId, reqBody.Email); err != nil {
		if errors.Is(err, roles.ErrInviteRoleNotGrantable) {
			return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You can only grant permissions you hold yourself"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(
		send_workspace_invite,
		userEmail,
		workspaceId,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"email": reqBody.Email},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Invite sent successfully")))
	return nil
}

func revokeWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	reqBody := contracts.RevokeWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			revoke_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.InviteID == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "invite_id is required"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	rowsAffected, err := queries.DeleteWorkspaceInvite(r.Context(), repository.DeleteWorkspaceInviteParams{
		ID:          reqBody.InviteID,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		go utils.LogError(
			revoke_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	if rowsAffected == 0 {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
	}

	go utils.LogInfo(
		revoke_workspace_invite,
		userEmail,
		workspaceId,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"invite_id": reqBody.InviteID.String()},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Invite revoked successfully")))
	return nil
}

func resendWorkspaceInvite(w http.ResponseWriter, r *http.Request) error {
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	if userId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.ResendWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	invite, err := queries.GetInviteById(r.Context(), reqBody.InviteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	// only the invited address may trigger a resend, and a miss looks like any
	// other unknown invite so ids cannot be probed
	if !strings.EqualFold(invite.Email, normalizeEmail(userEmail)) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invite not found"))
	}

	genericMessage := i18n.ToLocalStringCtx(r.Context(), "If the invitation still exists, a new invitation email has been sent")
	if !utils.AllowInviteEmail(invite.Email) {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
		return nil
	}

	if err := invites.Resend(r.Context(), queries, invite); err != nil {
		go utils.LogError(
			resend_workspace_invite,
			userEmail,
			invite.WorkspaceID,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(
		resend_workspace_invite,
		userEmail,
		invite.WorkspaceID,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"invite_id": invite.ID.String()},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, genericMessage))
	return nil
}

func getWorkspaceInvitesForWorkspace(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	invites, err := repository.New(pgConn).GetWorkspaceInvitesByWorkspaceId(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	records := make([]contracts.WorkspaceInviteRecord, 0, len(invites))
	for _, invite := range invites {
		records = append(records, contracts.WorkspaceInviteRecordFromModel(invite))
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(
		records,
		i18n.ToLocalStringCtx(r.Context(), "Workspace invites fetched successfully"),
	))
	return nil
}

func getWorkspaceInvites(w http.ResponseWriter, r *http.Request) error {
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	if user.ID == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	invites, err := queries.GetWorkspaceInviteByEmail(r.Context(), user.Email)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pending := make([]contracts.WorkspaceInvite, 0, len(invites))
	for _, invite := range invites {
		pending = append(pending, contracts.WorkspaceInviteFromRow(invite))
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(
		pending,
		i18n.ToLocalStringCtx(r.Context(), "Workspace invites fetched successfully"),
	))
	return nil
}
