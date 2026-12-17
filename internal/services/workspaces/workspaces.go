// Package workspaces is the workspace lifecycle domain shared by HTTP and workers.
package workspaces

import (
	"context"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/roles"

	"github.com/google/uuid"
)

// CreateInput is the workspace fields a caller can set.
type CreateInput struct {
	Name        string
	Color       string
	Description string
}

// Create makes the workspace, its owner membership, the owner's admin grant and the default roles in one transaction.
func Create(ctx context.Context, userId uuid.UUID, input CreateInput) (repository.Workspace, error) {
	newWorkspaceId, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.Workspace{}, err
	}
	newBarePermissionId, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.Workspace{}, err
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.Workspace{}, err
	}
	queries := repository.New(pgConn)
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return repository.Workspace{}, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	workspace, err := txQueries.CreateWorkspace(ctx, repository.CreateWorkspaceParams{
		ID:          newWorkspaceId,
		CreatedByID: userId,
		Name:        input.Name,
		Color:       input.Color,
		Description: &input.Description,
	})
	if err != nil {
		return repository.Workspace{}, err
	}

	if err := txQueries.AddUserToWorkspace(ctx, repository.AddUserToWorkspaceParams{
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
	}); err != nil {
		return repository.Workspace{}, err
	}

	if err := txQueries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID:          newBarePermissionId,
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelAdmin,
	}); err != nil {
		return repository.Workspace{}, err
	}

	if err := roles.SeedDefaultRoles(ctx, txQueries, newWorkspaceId, userId); err != nil {
		return repository.Workspace{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return repository.Workspace{}, err
	}
	return workspace, nil
}
