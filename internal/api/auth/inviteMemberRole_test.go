package auth

import (
	"context"
	"errors"
	"testing"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/roles"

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

func TestDefaultMemberRolePermissionsCoverEveryObjectType(t *testing.T) {
	objectTypes := []repository.ObjectType{
		repository.UserObjectType,
		repository.WorkspaceObjectType,
		repository.WorkspaceInviteObjectType,
		repository.FormObjectType,
		repository.FormResponsesObjectType,
		repository.FormAnalysisObjectType,
		repository.PermissionObjectType,
		repository.RoleObjectType,
		repository.ActivityObjectType,
		repository.CalendarEventObjectType,
		repository.TaskObjectType,
		repository.ProjectObjectType,
		repository.WorkflowObjectType,
		repository.AgentObjectType,
	}

	permissions := roles.DefaultMemberRolePermissions()
	if len(permissions) != len(objectTypes) {
		t.Fatalf("got %d permissions, want one per object type (%d)", len(permissions), len(objectTypes))
	}

	seen := map[repository.ObjectType]bool{}
	for _, permission := range permissions {
		if permission.Level != repository.PermissionLevelRead {
			t.Errorf("%s permission level = %d, want read", permission.ObjectType, permission.Level)
		}
		if permission.ObjectID != uuid.Nil {
			t.Errorf("%s permission must be workspace-wide, got object id %s", permission.ObjectType, permission.ObjectID)
		}
		if seen[permission.ObjectType] {
			t.Errorf("%s permission listed twice", permission.ObjectType)
		}
		seen[permission.ObjectType] = true
	}

	for _, objectType := range objectTypes {
		if !seen[objectType] {
			t.Errorf("missing permission for object type %s", objectType)
		}
	}
}

func TestAssignDefaultMemberRoleFailsWhenAssignmentAddsNoRow(t *testing.T) {
	invite := repository.WorkspaceInvite{
		ID:          uuid.New(),
		WorkspaceID: uuid.New(),
		CreatedByID: uuid.New(),
	}
	queries := &fakeRoleQueries{
		roles:       []repository.Role{{ID: uuid.New(), Name: roles.DefaultMemberRoleName}},
		assignNoRow: true,
	}

	if err := roles.AssignDefaultMemberRole(context.Background(), queries, invite, uuid.New()); err == nil {
		t.Fatal("a role assignment that adds no row must fail acceptance")
	}
}

func TestAssignDefaultMemberRoleSkipsAnExistingAssignment(t *testing.T) {
	invite := repository.WorkspaceInvite{
		ID:          uuid.New(),
		WorkspaceID: uuid.New(),
		CreatedByID: uuid.New(),
	}
	memberRole := repository.Role{ID: uuid.New(), Name: roles.DefaultMemberRoleName}
	queries := &fakeRoleQueries{
		roles:     []repository.Role{memberRole},
		userRoles: []repository.Role{memberRole},
	}

	if err := roles.AssignDefaultMemberRole(context.Background(), queries, invite, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(queries.assigned) != 0 {
		t.Fatalf("assigned the role %d more times, want no duplicate assignment", len(queries.assigned))
	}
}

func TestAssignDefaultMemberRoleAssignsTheMemberRole(t *testing.T) {
	invite := repository.WorkspaceInvite{
		ID:          uuid.New(),
		WorkspaceID: uuid.New(),
		CreatedByID: uuid.New(),
	}
	userId := uuid.New()
	memberRole := repository.Role{ID: uuid.New(), Name: roles.DefaultMemberRoleName}
	queries := &fakeRoleQueries{roles: []repository.Role{memberRole}}

	if err := roles.AssignDefaultMemberRole(context.Background(), queries, invite, userId); err != nil {
		t.Fatal(err)
	}
	if len(queries.assigned) != 1 {
		t.Fatalf("assigned %d roles, want 1", len(queries.assigned))
	}
	if got := queries.assigned[0]; got.RoleID != memberRole.ID || got.UserID != userId || got.WorkspaceID != invite.WorkspaceID {
		t.Errorf("assigned %+v, want role %s to user %s in workspace %s", got, memberRole.ID, userId, invite.WorkspaceID)
	}
}

func elevatedMemberRole() repository.Role {
	return repository.Role{
		ID:   uuid.New(),
		Name: roles.DefaultMemberRoleName,
		Permissions: repository.RolePermissions{{
			ObjectType: repository.WorkspaceObjectType,
			Level:      repository.PermissionLevelAdmin,
		}},
	}
}

func TestAssignDefaultMemberRoleRefusesAnElevatedMemberRole(t *testing.T) {
	invite := repository.WorkspaceInvite{
		ID:          uuid.New(),
		WorkspaceID: uuid.New(),
		CreatedByID: uuid.New(),
	}
	queries := &fakeRoleQueries{roles: []repository.Role{elevatedMemberRole()}}

	if err := roles.AssignDefaultMemberRole(context.Background(), queries, invite, uuid.New()); !errors.Is(err, roles.ErrInviteRoleNotGrantable) {
		t.Fatalf("err = %v, want %v", err, roles.ErrInviteRoleNotGrantable)
	}
	if len(queries.assigned) != 0 {
		t.Fatalf("assigned %d roles from an ungrantable invite, want 0", len(queries.assigned))
	}
}
