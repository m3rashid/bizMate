// Package projects is the project persistence shared by HTTP handlers and agent tools.
// Callers own validation, permissions and error messages; this package owns the transactional writes.
package projects

import (
	"context"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Create inserts a project and its members in one transaction.
func Create(ctx context.Context, queries *repository.Queries, project repository.CreateProjectParams, members []uuid.UUID) (repository.Project, error) {
	var created repository.Project
	err := queries.WithinTx(ctx, func(tx *repository.Queries) error {
		var err error
		created, err = tx.CreateProject(ctx, project)
		if err != nil {
			return err
		}
		return repository.ReplaceProjectMembers(ctx, tx, created.ID, created.WorkspaceID, members)
	})
	return created, err
}

// Update changes a project and, when members is non-nil, replaces its members in one transaction.
func Update(ctx context.Context, queries *repository.Queries, project repository.UpdateProjectParams, members *[]uuid.UUID) error {
	return queries.WithinTx(ctx, func(tx *repository.Queries) error {
		if err := tx.UpdateProject(ctx, project); err != nil {
			return err
		}
		if members == nil {
			return nil
		}
		return repository.ReplaceProjectMembers(ctx, tx, project.ID, project.WorkspaceID, *members)
	})
}

// Delete removes a project and unassigns its tasks in one transaction; the tasks themselves survive.
func Delete(ctx context.Context, queries *repository.Queries, projectID, workspaceID uuid.UUID) error {
	return queries.WithinTx(ctx, func(tx *repository.Queries) error {
		if err := tx.UnassignProjectFromTasks(ctx, repository.UnassignProjectFromTasksParams{
			ProjectID:   pgtype.UUID{Bytes: projectID, Valid: true},
			WorkspaceID: workspaceID,
		}); err != nil {
			return err
		}
		return tx.DeleteProject(ctx, repository.DeleteProjectParams{ID: projectID, WorkspaceID: workspaceID})
	})
}
