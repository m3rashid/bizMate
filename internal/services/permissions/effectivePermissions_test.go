package permissions

import (
	"context"
	"errors"
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

type fakePermissionQueries struct {
	roles     []repository.Role
	rolesErr  error
	bare      []repository.BarePermission
	bareErr   error
	calls     int
	lastUser  uuid.UUID
	lastSpace uuid.UUID
}

func (f *fakePermissionQueries) GetRolesByUserId(_ context.Context, params repository.GetRolesByUserIdParams) ([]repository.Role, error) {
	f.calls++
	f.lastUser, f.lastSpace = params.UserID, params.WorkspaceID
	return f.roles, f.rolesErr
}

func (f *fakePermissionQueries) GetUserBarePermissions(_ context.Context, params repository.GetUserBarePermissionsParams) ([]repository.BarePermission, error) {
	f.lastUser, f.lastSpace = params.UserID, params.WorkspaceID
	return f.bare, f.bareErr
}

func TestEffectivePermissionsMergesRolesAndBareGrants(t *testing.T) {
	userId, workspaceId := uuid.New(), uuid.New()
	read := repository.SingleRolePermission{ObjectType: repository.TaskObjectType, Level: repository.PermissionLevelRead}
	create := repository.SingleRolePermission{ObjectType: repository.ProjectObjectType, Level: repository.PermissionLevelCreate}

	queries := &fakePermissionQueries{
		roles: []repository.Role{{Permissions: repository.RolePermissions{read}}},
		bare:  []repository.BarePermission{{ObjectType: create.ObjectType, UserID: userId, Level: create.Level}},
	}

	held, err := EffectivePermissions(context.Background(), queries, userId, workspaceId)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if queries.lastUser != userId || queries.lastSpace != workspaceId {
		t.Fatalf("queried user/workspace = %s/%s, want %s/%s", queries.lastUser, queries.lastSpace, userId, workspaceId)
	}
	if len(held) != 2 {
		t.Fatalf("held = %v, want 2 grants", held)
	}
	if !Allows(held, repository.TaskObjectType, repository.PermissionLevelRead) {
		t.Fatal("role grant lost")
	}
	if !Allows(held, repository.ProjectObjectType, repository.PermissionLevelCreate) {
		t.Fatal("bare grant lost")
	}
}

func TestEffectivePermissionsPropagatesErrors(t *testing.T) {
	boom := errors.New("boom")
	if _, err := EffectivePermissions(context.Background(), &fakePermissionQueries{rolesErr: boom}, uuid.New(), uuid.New()); !errors.Is(err, boom) {
		t.Fatalf("roles error = %v, want %v", err, boom)
	}
	if _, err := EffectivePermissions(context.Background(), &fakePermissionQueries{bareErr: boom}, uuid.New(), uuid.New()); !errors.Is(err, boom) {
		t.Fatalf("bare grants error = %v, want %v", err, boom)
	}
}
