package contracts

import (
	"encoding/json"
	"testing"

	"bizMate/internal/data/repository"
)

// jsonKeys uses zero values: the point is which fields each converter emits, not their contents.
func jsonKeys(t *testing.T, value any) map[string]bool {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	keys := map[string]bool{}
	for key := range out {
		keys[key] = true
	}
	return keys
}

// TestContractParityWithModels fails when a repository field stops reaching its contract
// (or a contract field loses its source). Each allow-list entry is an intentional difference.
func TestContractParityWithModels(t *testing.T) {
	tests := []struct {
		name         string
		model        any
		contract     any
		onlyModel    []string
		onlyContract []string
	}{
		{
			name:     "workspace",
			model:    repository.Workspace{},
			contract: WorkspaceFromModel(repository.Workspace{}),
		},
		{
			name:     "form",
			model:    repository.Form{},
			contract: FormFromModel(repository.Form{}),
		},
		{
			name:     "task",
			model:    repository.Task{},
			contract: TaskFromModel(repository.Task{}),
		},
		{
			name:         "role",
			model:        repository.Role{},
			contract:     RoleFromModel(repository.Role{}, "", nil),
			onlyContract: []string{"display_name"},
		},
		{
			name:         "calendar event",
			model:        repository.CalendarEvent{},
			contract:     CalendarEventFromModel(repository.CalendarEvent{}),
			onlyContract: []string{"participants"},
		},
		{
			name:     "notification",
			model:    repository.Notification{},
			contract: NotificationFromModel(repository.Notification{}),
		},
		{
			name:     "agent",
			model:    repository.Agent{},
			contract: AgentFromModel(repository.Agent{}),
		},
		{
			name:     "agent run",
			model:    repository.AgentRun{},
			contract: AgentRunFromModel(repository.AgentRun{}),
		},
		{
			name:     "approval request",
			model:    repository.ApprovalRequest{},
			contract: ApprovalRequestFromModel(repository.ApprovalRequest{}),
		},
		{
			name:     "workspace invite record",
			model:    repository.WorkspaceInvite{},
			contract: WorkspaceInviteRecordFromModel(repository.WorkspaceInvite{}),
		},
		{
			name:     "role permission",
			model:    repository.SingleRolePermission{},
			contract: RolePermissionFromModel(repository.SingleRolePermission{}),
		},
		{
			name:     "bare permission",
			model:    repository.BarePermission{},
			contract: BarePermissionFromModel(repository.BarePermission{}),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			modelKeys := jsonKeys(t, test.model)
			contractKeys := jsonKeys(t, test.contract)
			for _, key := range test.onlyModel {
				if !modelKeys[key] {
					t.Fatalf("allow-listed model key %q does not exist", key)
				}
				delete(modelKeys, key)
			}
			for _, key := range test.onlyContract {
				if !contractKeys[key] {
					t.Fatalf("allow-listed contract key %q does not exist", key)
				}
				delete(contractKeys, key)
			}
			for key := range modelKeys {
				if !contractKeys[key] {
					t.Errorf("model field %q is missing from the contract", key)
				}
			}
			for key := range contractKeys {
				if !modelKeys[key] {
					t.Errorf("contract field %q has no model source", key)
				}
			}
			if len(test.onlyModel) > 0 || len(test.onlyContract) > 0 {
				t.Logf("intentional differences: model-only %v, contract-only %v", test.onlyModel, test.onlyContract)
			}
		})
	}
}
