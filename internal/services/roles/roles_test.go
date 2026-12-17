package roles

import (
	"context"
	"errors"
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

type fakeRoleQueries struct {
	roles           []repository.Role
	listErr         error
	userRoles       []repository.Role
	userRolesErr    error
	barePermissions []repository.BarePermission
	bareErr         error
	created         []repository.CreateRoleParams
	createErr       error
	assigned        []repository.AddUserToRoleParams
	assignErr       error
	assignNoRow     bool
}

func (f *fakeRoleQueries) GetAllRolesByWorkspaceId(context.Context, uuid.UUID) ([]repository.Role, error) {
	return f.roles, f.listErr
}

func (f *fakeRoleQueries) GetRolesByUserId(context.Context, repository.GetRolesByUserIdParams) ([]repository.Role, error) {
	return f.userRoles, f.userRolesErr
}

func (f *fakeRoleQueries) GetUserBarePermissions(context.Context, repository.GetUserBarePermissionsParams) ([]repository.BarePermission, error) {
	return f.barePermissions, f.bareErr
}

func (f *fakeRoleQueries) CreateRole(_ context.Context, params repository.CreateRoleParams) error {
	f.created = append(f.created, params)
	return f.createErr
}

func (f *fakeRoleQueries) AddUserToRole(_ context.Context, params repository.AddUserToRoleParams) (int64, error) {
	f.assigned = append(f.assigned, params)
	if f.assignErr != nil {
		return 0, f.assignErr
	}
	if f.assignNoRow {
		return 0, nil
	}
	return 1, nil
}

func TestEnsureMemberRoleReusesExistingRole(t *testing.T) {
	workspaceId, creatorId := uuid.New(), uuid.New()
	existing := repository.Role{ID: uuid.New(), Name: "member", WorkspaceID: workspaceId}
	queries := &fakeRoleQueries{roles: []repository.Role{existing}}

	role, err := EnsureMemberRole(context.Background(), queries, workspaceId, creatorId)
	if err != nil {
		t.Fatal(err)
	}
	if role.ID != existing.ID {
		t.Fatalf("got role %s, want the existing %s", role.ID, existing.ID)
	}
	if len(queries.created) != 0 {
		t.Fatalf("reused role but created %d", len(queries.created))
	}
}

func TestEnsureMemberRoleCreatesDefaultMemberRole(t *testing.T) {
	workspaceId, creatorId := uuid.New(), uuid.New()
	queries := &fakeRoleQueries{
		// the inviter is a workspace admin, as the workspace creator is
		barePermissions: []repository.BarePermission{{
			ObjectType: repository.WorkspaceObjectType,
			Level:      repository.PermissionLevelAdmin,
		}},
	}

	role, err := EnsureMemberRole(context.Background(), queries, workspaceId, creatorId)
	if err != nil {
		t.Fatal(err)
	}
	if len(queries.created) != 1 {
		t.Fatalf("created %d roles, want 1", len(queries.created))
	}

	created := queries.created[0]
	if created.ID != role.ID || created.ID == uuid.Nil {
		t.Errorf("returned role id %s does not match created id %s", role.ID, created.ID)
	}
	if created.Name != DefaultMemberRoleName {
		t.Errorf("role name = %q, want %q", created.Name, DefaultMemberRoleName)
	}
	if created.Description == nil || *created.Description != DefaultMemberRoleDescription {
		t.Errorf("role description = %v, want %q", created.Description, DefaultMemberRoleDescription)
	}
	if created.WorkspaceID != workspaceId || created.CreatedByID != creatorId {
		t.Errorf("role workspace/creator = %s/%s, want %s/%s", created.WorkspaceID, created.CreatedByID, workspaceId, creatorId)
	}
	if len(created.Permissions) != len(DefaultMemberRolePermissions()) {
		t.Errorf("role has %d permissions, want %d", len(created.Permissions), len(DefaultMemberRolePermissions()))
	}
}

func elevatedMemberRole() repository.Role {
	return repository.Role{
		ID:   uuid.New(),
		Name: DefaultMemberRoleName,
		Permissions: repository.RolePermissions{{
			ObjectType: repository.WorkspaceObjectType,
			Level:      repository.PermissionLevelAdmin,
		}},
	}
}

func TestEnsureMemberRoleRefusesARoleTheInviterCannotGrant(t *testing.T) {
	workspaceId, creatorId := uuid.New(), uuid.New()
	queries := &fakeRoleQueries{roles: []repository.Role{elevatedMemberRole()}}

	if _, err := EnsureMemberRole(context.Background(), queries, workspaceId, creatorId); !errors.Is(err, ErrInviteRoleNotGrantable) {
		t.Fatalf("err = %v, want %v", err, ErrInviteRoleNotGrantable)
	}
}

func TestEnsureMemberRoleAllowsARoleTheInviterHolds(t *testing.T) {
	workspaceId, creatorId := uuid.New(), uuid.New()
	elevated := elevatedMemberRole()
	queries := &fakeRoleQueries{
		roles: []repository.Role{elevated},
		barePermissions: []repository.BarePermission{{
			ObjectType: repository.WorkspaceObjectType,
			Level:      repository.PermissionLevelAdmin,
		}},
	}

	role, err := EnsureMemberRole(context.Background(), queries, workspaceId, creatorId)
	if err != nil {
		t.Fatal(err)
	}
	if role.ID != elevated.ID {
		t.Fatalf("got role %s, want %s", role.ID, elevated.ID)
	}
}

func TestEnsureMemberRoleDoesNotCreateWhenInviterCannotGrantIt(t *testing.T) {
	queries := &fakeRoleQueries{}

	if _, err := EnsureMemberRole(context.Background(), queries, uuid.New(), uuid.New()); !errors.Is(err, ErrInviteRoleNotGrantable) {
		t.Fatalf("err = %v, want %v", err, ErrInviteRoleNotGrantable)
	}
	if len(queries.created) != 0 {
		t.Fatalf("created %d roles for a refused invite, want 0", len(queries.created))
	}
}
