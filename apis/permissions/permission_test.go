package permissions

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestPermissionMatchesRequiresWorkspaceWideGrant(t *testing.T) {
	permission := repository.SingleRolePermission{
		ObjectType: repository.FormObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelRead,
	}
	if !permissionMatches(permission, repository.FormObjectType, repository.PermissionLevelRead) {
		t.Fatal("workspace-wide read grant should match")
	}

	permission.ObjectID = uuid.New()
	if permissionMatches(permission, repository.FormObjectType, repository.PermissionLevelRead) {
		t.Fatal("object-specific grant must not become workspace-wide")
	}
}

func TestHasObjectScopedPermissions(t *testing.T) {
	if hasObjectScopedPermissions(repository.RolePermissions{{ObjectID: uuid.Nil}}) {
		t.Fatal("nil object id is a workspace-wide grant")
	}
	if !hasObjectScopedPermissions(repository.RolePermissions{{ObjectID: uuid.New()}}) {
		t.Fatal("non-nil object id must be rejected until scoped checks are supported")
	}
}

func TestCanGrantPermissions(t *testing.T) {
	// the exact escalation from the audit: a bare permission-creator must not
	// be able to mint a workspace-admin grant for themselves or anyone else
	permissionCreatorOnly := repository.RolePermissions{{
		ObjectType: repository.PermissionObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate,
	}}
	if CanGrantPermissions(permissionCreatorOnly, repository.RolePermissions{{
		ObjectType: repository.WorkspaceObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelAdmin,
	}}) {
		t.Fatal("permission-create holder must not be able to grant workspace admin")
	}

	// delegation within held powers is allowed
	if !CanGrantPermissions(permissionCreatorOnly, repository.RolePermissions{{
		ObjectType: repository.PermissionObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate,
	}}) {
		t.Fatal("granting exactly what the caller holds must be allowed")
	}

	// combined levels require holding every bit
	formCreatorOnly := repository.RolePermissions{{
		ObjectType: repository.FormObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate,
	}}
	if CanGrantPermissions(formCreatorOnly, repository.RolePermissions{{
		ObjectType: repository.FormObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelCreate | repository.PermissionLevelUpdate,
	}}) {
		t.Fatal("holding only create must not allow granting create|update")
	}

	// workspace admins cover everything
	workspaceAdmin := append(formCreatorOnly, repository.SingleRolePermission{
		ObjectType: repository.WorkspaceObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelAdmin,
	})
	if !CanGrantPermissions(workspaceAdmin, repository.RolePermissions{{
		ObjectType: repository.CalendarEventObjectType,
		ObjectID:   uuid.Nil,
		Level:      repository.PermissionLevelAll,
	}}) {
		t.Fatal("workspace admin must be able to grant any level")
	}

	// object-scoped requests are refused outright
	if CanGrantPermissions(workspaceAdmin, repository.RolePermissions{{ObjectID: uuid.New()}}) {
		t.Fatal("object-scoped grants are not supported and must be refused")
	}
}

func TestLocalizeDefaultRoleKeepsStoredName(t *testing.T) {
	description := "Default role for invited workspace members"
	stored := repository.Role{ID: uuid.New(), Name: "Member", Description: &description}

	var got contracts.Role
	handler := i18n.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = localizeDefaultRole(r.Context(), stored)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Language", "hi")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	// the editor round-trips these fields, so a Hindi read must not rewrite them
	if got.Name != "Member" {
		t.Fatalf("stored role name was rewritten to %q", got.Name)
	}
	if got.Description == nil || *got.Description != description {
		t.Fatalf("stored role description was rewritten to %v", got.Description)
	}
	if got.DisplayName != "सदस्य" {
		t.Fatalf("display name = %q, want the Hindi label", got.DisplayName)
	}
	if got.DisplayDescription == nil || *got.DisplayDescription != "आमंत्रित वर्कस्पेस सदस्यों के लिए डिफ़ॉल्ट भूमिका" {
		t.Fatalf("display description = %v, want the Hindi label", got.DisplayDescription)
	}
}

func TestSetupHTTPRegistersAllRoutes(t *testing.T) {
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/permissions", mux)

	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/ws/permissions/all"},
		{http.MethodGet, "/api/ws/permissions/user-roles/u1/all"},
		{http.MethodGet, "/api/ws/permissions/user-bare-permissions/u1/all"},
		{http.MethodGet, "/api/ws/permissions/roles/all"},
		{http.MethodGet, "/api/ws/permissions/roles/one/r1"},
		{http.MethodPost, "/api/ws/permissions/roles/create"},
		{http.MethodPost, "/api/ws/permissions/roles/update"},
		{http.MethodPost, "/api/ws/permissions/roles/delete"},
		{http.MethodPost, "/api/ws/permissions/roles/add-user"},
		{http.MethodPost, "/api/ws/permissions/roles/remove-user"},
		{http.MethodPost, "/api/ws/permissions/add-bare-permission"},
		{http.MethodPost, "/api/ws/permissions/remove-bare-permission"},
	}

	for _, route := range routes {
		req := httptest.NewRequest(route.method, route.path, nil)
		if _, pattern := mux.Handler(req); pattern == "" {
			t.Fatalf("%s %s is not registered", route.method, route.path)
		}
	}
}
