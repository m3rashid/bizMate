package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrProjectMember marks a failed member insert, as opposed to a failed clear or a database error.
var ErrProjectMember = errors.New("project member")

// ReplaceProjectMembers clears and re-adds a project's members with the two generated queries.
func ReplaceProjectMembers(ctx context.Context, queries *Queries, projectID, workspaceID uuid.UUID, members []uuid.UUID) error {
	if err := queries.RemoveAllProjectMembers(ctx, RemoveAllProjectMembersParams{ProjectID: projectID, WorkspaceID: workspaceID}); err != nil {
		return err
	}
	for _, member := range members {
		if err := queries.AddProjectMember(ctx, AddProjectMemberParams{ProjectID: projectID, UserID: member, WorkspaceID: workspaceID}); err != nil {
			return fmt.Errorf("%w: %v", ErrProjectMember, err)
		}
	}
	return nil
}
