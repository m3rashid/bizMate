package auth

import (
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func checkWorkspace(ctx *fiber.Ctx) error {
	_workspaceId := ctx.Params("workspaceId")
	if _workspaceId == "" {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	workspaceUuid, err := utils.StringToUuid(_workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if workspaceUuid == uuid.Nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if _, ok := getWorkSpaceFromCache(workspaceUuid); ok {
		// unauthenticated existence check: expose validity only, not workspace data
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(true, i18n.ToLocalString(ctx, "Valid Workspace")),
		)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(ctx.Context(), workspaceUuid)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	go addWorkSpaceToCache(workspace)
	// unauthenticated existence check: expose validity only, not workspace data
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(true, i18n.ToLocalString(ctx, "Valid Workspace")),
	)
}

func getWorkspaces(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspaces, err := queries.GetCurrentUserWorkspaces(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	for _, workspace := range workspaces {
		go addWorkSpaceToCache(workspace)
	}

	if len(workspaces) == 0 {
		workspaces = []repository.Workspace{}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(workspaces, i18n.ToLocalString(ctx, "Users workspaces fetched successfully")),
	)
}

func createWorkspace(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}
	reqBody := createWorkspaceReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			uuid.Nil,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	newWorkspaceId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	newBarePermissionId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	txQueries := queries.WithTx(tx)

	workspace, err := txQueries.CreateWorkspace(ctx.Context(), repository.CreateWorkspaceParams{
		ID:          newWorkspaceId,
		CreatedByID: userId,
		Name:        reqBody.Name,
		Color:       reqBody.Color,
		Description: &reqBody.Description,
	})

	if err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err = txQueries.AddUserToWorkspace(ctx.Context(), repository.AddUserToWorkspaceParams{
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
	}); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := txQueries.AddBarePermissionToUser(ctx.Context(), repository.AddBarePermissionToUserParams{
		ID:          newBarePermissionId,
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelAdmin,
	}); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	err = tx.Commit(ctx.Context())
	if err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	go addWorkSpaceToCache(workspace)
	go utils.LogInfo(
		create_workspace,
		userEmail,
		newWorkspaceId,
		repository.WorkspaceObjectType,
		repository.LogData{"name": workspace.Name},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(workspace, i18n.ToLocalString(ctx, "Workspace created successfully")),
	)
}

func removeUserFromWorkspace(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}
	reqBody := removeUserFromWorkspaceReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			remove_user_from_workspace,
			userEmail,
			workspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if err := queries.RemoveUserFromWorkspace(ctx.Context(), repository.RemoveUserFromWorkspaceParams{
		UserID:      reqBody.UserID,
		WorkspaceID: workspaceId,
	}); err != nil {
		go utils.LogError(
			remove_user_from_workspace,
			userEmail,
			workspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(
		remove_user_from_workspace,
		userEmail,
		workspaceId,
		repository.WorkspaceObjectType,
		repository.LogData{"userId": reqBody.UserID.String()},
	)
	go func() {
		// removal notification is best-effort: a missing mailer config must not block removal
		removedUser, err := queries.GetUserById(context.Background(), reqBody.UserID)
		if err != nil {
			utils.LogError(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
			return
		}
		workspace, err := queries.GetWorkspaceById(context.Background(), workspaceId)
		if err != nil {
			utils.LogError(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
			return
		}
		if err := mailer.EmailRemovedFromWorkspaceStatusUpdateToUser(
			removedUser.Locale,
			removedUser.Email,
			removedUser.Name,
			workspace.Name,
		).Send(); err != nil {
			utils.LogError(
				remove_user_from_workspace,
				userEmail,
				workspaceId,
				repository.WorkspaceObjectType,
				repository.LogData{"error": err.Error()},
			)
		}
	}()
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "User removed from workspace successfully")),
	)
}
