package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newWorkspace seeds a workspace owned by the fixture user, with that user as
// its only member.
func newWorkspace(t *testing.T, env *harness.Env) repository.Workspace {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	description := "handler test"
	workspace, err := env.Queries.CreateWorkspace(context.Background(), repository.CreateWorkspaceParams{
		ID: id, Name: "Handler workspace", Color: "#000000", Description: &description, CreatedByID: env.User.ID,
	})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := env.Queries.AddUserToWorkspace(context.Background(), repository.AddUserToWorkspaceParams{UserID: env.User.ID, WorkspaceID: id}); err != nil {
		t.Fatalf("add owner: %v", err)
	}
	// workspace-admin, the same grant the fixture workspace carries
	if err := env.Queries.AddBarePermissionToUser(context.Background(), repository.AddBarePermissionToUserParams{
		ID: uuid.Must(uuid.NewV7()), UserID: env.User.ID, WorkspaceID: id,
		ObjectType: repository.WorkspaceObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelAdmin,
	}); err != nil {
		t.Fatalf("grant admin: %v", err)
	}
	return workspace
}

func newForm(t *testing.T, env *harness.Env, workspaceID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	active, anonymous, multiple := true, true, false
	if err := env.Queries.CreateForm(context.Background(), repository.CreateFormParams{
		ID: id, WorkspaceID: workspaceID, CreatedByID: env.User.ID,
		Title: "Handler form", Description: "handler test",
		Active: &active, SendResponseEmail: &active,
		AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
		FormBody: repository.FormBody{},
	}); err != nil {
		t.Fatalf("create form: %v", err)
	}
	return id
}

func newInvite(t *testing.T, env *harness.Env, workspaceID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if err := env.Queries.CreateWorkspaceInvite(context.Background(), repository.CreateWorkspaceInviteParams{
		ID: id, WorkspaceID: workspaceID, Email: "invitee@t.io", CreatedByID: env.User.ID,
	}); err != nil {
		t.Fatalf("create invite: %v", err)
	}
	return id
}

// Transferring ownership must only change the owner: every member (the new
// owner included) and pending invite stays reachable (MD-160).
func TestTransferOwnershipKeepsMembersAndInvites(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	workspace := newWorkspace(t, env)
	newOwner := env.AddMemberTo(t, workspace.ID, "New Owner")
	inviteID := newInvite(t, env, workspace.ID)

	res := doRequest(t, env.Token, http.MethodPost, fmt.Sprintf("/api/auth/%s/workspace/transfer-ownership", workspace.ID), map[string]any{"userId": newOwner.User.ID})
	if res.Status != http.StatusOK {
		t.Fatalf("transfer = %d, want 200 (%s)", res.Status, res.Raw)
	}

	updated, err := env.Queries.GetWorkspaceById(ctx, workspace.ID)
	if err != nil || updated.CreatedByID != newOwner.User.ID {
		t.Fatalf("workspace owner = %v, %v; want %s", updated.CreatedByID, err, newOwner.User.ID)
	}
	for _, userID := range []uuid.UUID{env.User.ID, newOwner.User.ID} {
		member, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{UserID: userID, WorkspaceID: workspace.ID})
		if err != nil || !member {
			t.Fatalf("user %s lost membership after the transfer (%v)", userID, err)
		}
	}
	if _, err := env.Queries.GetInviteById(ctx, inviteID); err != nil {
		t.Fatalf("pending invite disappeared after the transfer: %v", err)
	}
}

// Deleting a workspace removes access and closes its forms, and a cleanup
// failure must roll the whole thing back instead of reporting success
// (MD-157, MD-168).
func TestWorkspaceDeleteIsAtomic(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	deletePath := func(workspaceID uuid.UUID) string {
		return fmt.Sprintf("/api/auth/%s/workspace/delete", workspaceID)
	}

	t.Run("successful delete cleans up everything", func(t *testing.T) {
		workspace := newWorkspace(t, env)
		formID := newForm(t, env, workspace.ID)
		inviteID := newInvite(t, env, workspace.ID)

		res := doRequest(t, env.Token, http.MethodPost, deletePath(workspace.ID), map[string]any{"password": harness.Password})
		if res.Status != http.StatusOK {
			t.Fatalf("delete = %d, want 200 (%s)", res.Status, res.Raw)
		}

		if _, err := env.Queries.GetWorkspaceById(ctx, workspace.ID); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("deleted workspace still readable: %v", err)
		}
		if member, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{UserID: env.User.ID, WorkspaceID: workspace.ID}); err != nil || member {
			t.Fatalf("membership after delete = %v, %v; want false", member, err)
		}
		if _, err := env.Queries.GetInviteById(ctx, inviteID); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("invite survived the delete: %v", err)
		}
		if _, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: workspace.ID}); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("form is still served after the workspace delete: %v", err)
		}
		var active bool
		if err := env.Pool.QueryRow(ctx, "select active from forms where id = $1", formID).Scan(&active); err != nil || active {
			t.Fatalf("form active after the workspace delete = %v, %v; want false", active, err)
		}
	})

	t.Run("a cleanup failure rolls the delete back", func(t *testing.T) {
		workspace := newWorkspace(t, env)
		if _, err := env.Pool.Exec(ctx, "ALTER TABLE workspace_invites RENAME TO workspace_invites_hold"); err != nil {
			t.Fatalf("break the invite cleanup: %v", err)
		}
		defer func() {
			if _, err := env.Pool.Exec(ctx, "ALTER TABLE workspace_invites_hold RENAME TO workspace_invites"); err != nil {
				t.Fatalf("restore the invite table: %v", err)
			}
		}()

		res := doRequest(t, env.Token, http.MethodPost, deletePath(workspace.ID), map[string]any{"password": harness.Password})
		if res.Status != http.StatusInternalServerError {
			t.Fatalf("delete with a failing cleanup = %d, want 500 (%s)", res.Status, res.Raw)
		}

		if _, err := env.Queries.GetWorkspaceById(ctx, workspace.ID); err != nil {
			t.Fatalf("workspace must survive a failed delete: %v", err)
		}
		if member, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{UserID: env.User.ID, WorkspaceID: workspace.ID}); err != nil || !member {
			t.Fatalf("membership must survive a failed delete, got %v, %v", member, err)
		}
	})
}
