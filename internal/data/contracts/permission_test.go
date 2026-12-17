package contracts

import (
	"testing"

	"bizMate/internal/data/repository"
)

// The contract constants exist only for tygo's web unions; repository values are canonical, so the lists cannot drift.
func TestPermissionConstantsMirrorRepository(t *testing.T) {
	objectTypes := map[PermissionObjectType]repository.ObjectType{
		PermissionObjectTypeUser:            repository.UserObjectType,
		PermissionObjectTypeWorkspace:       repository.WorkspaceObjectType,
		PermissionObjectTypeWorkspaceInvite: repository.WorkspaceInviteObjectType,
		PermissionObjectTypeForm:            repository.FormObjectType,
		PermissionObjectTypeFormResponses:   repository.FormResponsesObjectType,
		PermissionObjectTypeFormAnalysis:    repository.FormAnalysisObjectType,
		PermissionObjectTypePermission:      repository.PermissionObjectType,
		PermissionObjectTypeRole:            repository.RoleObjectType,
		PermissionObjectTypeActivity:        repository.ActivityObjectType,
		PermissionObjectTypeCalendarEvent:   repository.CalendarEventObjectType,
		PermissionObjectTypeTask:            repository.TaskObjectType,
		PermissionObjectTypeProject:         repository.ProjectObjectType,
		PermissionObjectTypeWorkflow:        repository.WorkflowObjectType,
		PermissionObjectTypeAgent:           repository.AgentObjectType,
	}
	for got, want := range objectTypes {
		if got != want {
			t.Errorf("object type %q does not match repository %q", got, want)
		}
	}

	levels := map[PermissionLevel]repository.PermissionLevel{
		PermissionLevelNone:   repository.PermissionLevelNone,
		PermissionLevelRead:   repository.PermissionLevelRead,
		PermissionLevelCreate: repository.PermissionLevelCreate,
		PermissionLevelUpdate: repository.PermissionLevelUpdate,
		PermissionLevelDelete: repository.PermissionLevelDelete,
		PermissionLevelExport: repository.PermissionLevelExport,
		PermissionLevelAdmin:  repository.PermissionLevelAdmin,
	}
	for got, want := range levels {
		if got != want {
			t.Errorf("permission level %d does not match repository %d", got, want)
		}
	}
}
