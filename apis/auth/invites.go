package auth

import (
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func acceptOrRejectWorkspaceInvite(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	reqBody := acceptOrRejectWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			user_login,
			userEmail,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	if reqBody.InviteID == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "invite_id is required"))
	}

	if *reqBody.Accepted && strings.TrimSpace(reqBody.Token) == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invite token is required"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)

	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		go utils.LogError(
			user_login,
			userEmail,
			uuid.Nil,
			repository.UserObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if user.ID == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	// login already requires a verified address; keep the invariant local to the
	// invite path so an unverified account can never consume an invite
	if !user.EmailVerified {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "Please verify your email address first"))
	}

	if *reqBody.Accepted {
		tx, err := pgConn.Begin(ctx.Context())
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		txQueries := queries.WithTx(tx)

		invite, err := txQueries.GetInviteById(ctx.Context(), reqBody.InviteID)
		if err != nil {
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		// single-use, addressed to one email: invites are consumed by deletion, so no status check is needed
		if !strings.EqualFold(invite.Email, user.Email) {
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invite not found"))
		}

		if err := verifyWorkspaceInviteToken(reqBody.Token, invite); err != nil {
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invite link is invalid or has expired"))
		}

		if err := txQueries.AddUserToWorkspace(ctx.Context(), repository.AddUserToWorkspaceParams{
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
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		// accepting an invite must also grant a role, otherwise the new member
		// lands in the workspace with no permissions at all
		if err := assignDefaultMemberRole(ctx.Context(), txQueries, invite, userId); err != nil {
			go utils.LogError(
				accept_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error(), "invite_id": invite.ID.String()},
			)
			tx.Rollback(ctx.Context())
			if errors.Is(err, errInviteRoleNotGrantable) {
				return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You can only grant permissions you hold yourself"))
			}
			return fiber.NewError(fiber.StatusInternalServerError)
		}

		rowsAffected, err := txQueries.DeleteWorkspaceInvite(ctx.Context(), repository.DeleteWorkspaceInviteParams{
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
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if rowsAffected == 0 {
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Invite not found"))
		}

		if err := tx.Commit(ctx.Context()); err != nil {
			go utils.LogError(
				accept_workspace_invite,
				userEmail,
				uuid.Nil,
				repository.WorkspaceInviteObjectType,
				repository.LogData{"error": err.Error()},
			)
			tx.Rollback(ctx.Context())
			return fiber.NewError(fiber.StatusInternalServerError)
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
		invite, err := queries.GetInviteById(ctx.Context(), reqBody.InviteID)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		// only the invited email may consume an invite
		if !strings.EqualFold(invite.Email, user.Email) {
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invite not found"))
		}
		rowsAffected, err := queries.DeleteWorkspaceInvite(ctx.Context(), repository.DeleteWorkspaceInviteParams{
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
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if rowsAffected == 0 {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Invite not found"))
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

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(
			nil,
			utils.Ternary(
				*reqBody.Accepted,
				i18n.ToLocalString(ctx, "Invite accepted successfully"),
				i18n.ToLocalString(ctx, "Invite rejected successfully"),
			),
		),
	)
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

func sendWorkspaceInvite(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	reqBody := sendWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			send_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	reqBody.Email = normalizeEmail(reqBody.Email)

	uuidv7, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	inviteToken, err := generateWorkspaceInviteToken(uuidv7, workspaceId, reqBody.Email)
	if err != nil {
		go utils.LogError(
			send_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error(), "email": reqBody.Email},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// acceptance hands out the Member role, so the inviter must be able to
	// grant it: invite-create alone must not confer powers they lack
	if _, err := ensureMemberRole(ctx.Context(), queries, workspaceId, userId); err != nil {
		go utils.LogError(
			send_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		if errors.Is(err, errInviteRoleNotGrantable) {
			return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You can only grant permissions you hold yourself"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := queries.CreateWorkspaceInvite(ctx.Context(), repository.CreateWorkspaceInviteParams{
		ID:          uuidv7,
		WorkspaceID: workspaceId,
		Email:       reqBody.Email,
		CreatedByID: userId,
	}); err != nil {
		fmt.Println("error creating invite", err)
		go utils.LogError(
			send_workspace_invite,
			userEmail,
			uuid.Nil,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error(), "email": reqBody.Email},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(
		send_workspace_invite,
		userEmail,
		workspaceId,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"email": reqBody.Email},
	)
	go func() {
		// invitation emails are best-effort: a missing mailer config must not break the invite
		inviter, err := queries.GetUserById(context.Background(), userId)
		if err != nil {
			utils.LogError(send_workspace_invite, userEmail, workspaceId, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
			return
		}
		workspace, err := queries.GetWorkspaceById(context.Background(), workspaceId)
		if err != nil {
			utils.LogError(send_workspace_invite, userEmail, workspaceId, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error()})
			return
		}
		inviteeLang := i18n.English
		if invitee, err := queries.GetUserByEmail(context.Background(), reqBody.Email); err == nil {
			inviteeLang = invitee.Locale
		}
		if err := mailer.Enqueue(context.Background(), queries, mailer.EmailWorkspaceInvitationRequestToUser(
			inviteeLang,
			reqBody.Email,
			inviter.Name,
			workspace.Name,
			workspaceInviteLink(inviteToken),
		)); err != nil {
			utils.LogError(send_workspace_invite, userEmail, workspaceId, repository.WorkspaceInviteObjectType, repository.LogData{"error": err.Error(), "email": reqBody.Email})
		}
	}()
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Invite sent successfully")),
	)
}

func revokeWorkspaceInvite(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	reqBody := revokeWorkspaceInviteReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			revoke_workspace_invite,
			userEmail,
			workspaceId,
			repository.WorkspaceInviteObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	if reqBody.InviteID == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "invite_id is required"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	rowsAffected, err := queries.DeleteWorkspaceInvite(ctx.Context(), repository.DeleteWorkspaceInviteParams{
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
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rowsAffected == 0 {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Invite not found"))
	}

	go utils.LogInfo(
		revoke_workspace_invite,
		userEmail,
		workspaceId,
		repository.WorkspaceInviteObjectType,
		repository.LogData{"invite_id": reqBody.InviteID.String()},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Invite revoked successfully")),
	)
}

func getWorkspaceInvitesForWorkspace(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	invites, err := repository.New(pgConn).GetWorkspaceInvitesByWorkspaceId(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(
			utils.Ternary(len(invites) > 0, invites, make([]repository.WorkspaceInvite, 0)),
			i18n.ToLocalString(ctx, "Workspace invites fetched successfully"),
		),
	)
}

func getWorkspaceInvites(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if user.ID == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	invites, err := queries.GetWorkspaceInviteByEmail(ctx.Context(), user.Email)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(
			utils.Ternary(len(invites) > 0, invites, make([]repository.GetWorkspaceInviteByEmailRow, 0)),
			i18n.ToLocalString(ctx, "Workspace invites fetched successfully"),
		),
	)
}
