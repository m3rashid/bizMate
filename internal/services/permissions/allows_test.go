package permissions

import (
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func TestAllows(t *testing.T) {
	tests := []struct {
		name       string
		held       repository.RolePermissions
		objectType repository.ObjectType
		level      repository.PermissionLevel
		want       bool
	}{
		{
			name:       "combined level covers one of its bits",
			held:       repository.RolePermissions{{ObjectType: repository.TaskObjectType, Level: repository.PermissionLevelCreate | repository.PermissionLevelUpdate}},
			objectType: repository.TaskObjectType,
			level:      repository.PermissionLevelCreate,
			want:       true,
		},
		{
			name:       "missing bit is denied",
			held:       repository.RolePermissions{{ObjectType: repository.TaskObjectType, Level: repository.PermissionLevelCreate}},
			objectType: repository.TaskObjectType,
			level:      repository.PermissionLevelDelete,
			want:       false,
		},
		{
			name:       "other object type is denied",
			held:       repository.RolePermissions{{ObjectType: repository.TaskObjectType, Level: repository.PermissionLevelCreate}},
			objectType: repository.CalendarEventObjectType,
			level:      repository.PermissionLevelCreate,
			want:       false,
		},
		{
			name:       "workspace admin passes every check",
			held:       repository.RolePermissions{{ObjectType: repository.WorkspaceObjectType, Level: repository.PermissionLevelAdmin}},
			objectType: repository.CalendarEventObjectType,
			level:      repository.PermissionLevelDelete,
			want:       true,
		},
		{
			name:       "workspace admin combined with read still passes",
			held:       repository.RolePermissions{{ObjectType: repository.WorkspaceObjectType, Level: repository.PermissionLevelAdmin | repository.PermissionLevelRead}},
			objectType: repository.CalendarEventObjectType,
			level:      repository.PermissionLevelDelete,
			want:       true,
		},
		{
			name:       "object-scoped grant is not workspace-wide",
			held:       repository.RolePermissions{{ObjectType: repository.FormObjectType, ObjectID: uuid.New(), Level: repository.PermissionLevelRead}},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelRead,
			want:       false,
		},
		{
			name:       "empty grant is denied",
			held:       repository.RolePermissions{},
			objectType: repository.FormObjectType,
			level:      repository.PermissionLevelRead,
			want:       false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Allows(test.held, test.objectType, test.level); got != test.want {
				t.Fatalf("Allows() = %v, want %v", got, test.want)
			}
		})
	}
}
