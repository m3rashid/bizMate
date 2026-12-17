package agents

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func timeOrZero(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}

var projectStatuses = []string{"active", "paused", "completed", "archived"}

func normalizeProjectStatus(status string) (string, bool) {
	status = strings.TrimSpace(status)
	if status == "" {
		return "active", true
	}
	for _, known := range projectStatuses {
		if known == status {
			return status, true
		}
	}
	return "", false
}

func normalizeProjectName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 150 {
		return "", false
	}
	return name, true
}

// checkProjectMembers validates every member before any write, so a bad id cannot leave a half-applied project.
func checkProjectMembers(ctx context.Context, env ToolEnv, members []uuid.UUID) error {
	for _, member := range members {
		ok, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
			UserID: member, WorkspaceID: env.Actor.WorkspaceID,
		})
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvalidInput
		}
	}
	return nil
}

func replaceProjectMembers(ctx context.Context, queries *repository.Queries, projectID, workspaceID uuid.UUID, members []uuid.UUID) error {
	if err := queries.RemoveAllProjectMembers(ctx, repository.RemoveAllProjectMembersParams{ProjectID: projectID, WorkspaceID: workspaceID}); err != nil {
		return err
	}
	for _, member := range members {
		if err := queries.AddProjectMember(ctx, repository.AddProjectMemberParams{ProjectID: projectID, UserID: member, WorkspaceID: workspaceID}); err != nil {
			return err
		}
	}
	return nil
}

type createProjectInput struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	TargetDate  *time.Time  `json:"target_date"`
	Members     []uuid.UUID `json:"members"`
}

func createProjectTool() Tool {
	return NewQueriesTool("projects.create", func(ctx context.Context, env ToolEnv, in createProjectInput) (map[string]string, error) {
		name, ok := normalizeProjectName(in.Name)
		if !ok {
			return nil, ErrInvalidInput
		}
		status, ok := normalizeProjectStatus(in.Status)
		if !ok {
			return nil, ErrInvalidInput
		}
		if err := checkProjectMembers(ctx, env, in.Members); err != nil {
			return nil, err
		}

		id := env.ObjectID
		if id == uuid.Nil {
			generated, err := shared.GenerateUuidV7()
			if err != nil {
				return nil, err
			}
			id = generated
		}
		if _, err := env.Queries.CreateProject(ctx, repository.CreateProjectParams{
			ID:          id,
			WorkspaceID: env.Actor.WorkspaceID,
			Name:        name,
			Description: in.Description,
			Status:      status,
			TargetDate:  pgtype.Timestamptz{Time: timeOrZero(in.TargetDate), Valid: in.TargetDate != nil},
			CreatedByID: env.Actor.UserID,
		}); err != nil {
			return nil, err
		}
		if err := replaceProjectMembers(ctx, env.Queries, id, env.Actor.WorkspaceID, in.Members); err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[createProjectInput, map[string]string]{
		Description: "Create a project, optionally with members. The change is proposed and needs approval unless the agent may act within scope.",
		Schema:      json.RawMessage(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"},"description":{"type":"string"},"status":{"type":"string","enum":["active","paused","completed","archived"]},"target_date":{"type":"string","description":"RFC3339"},"members":{"type":"array","items":{"type":"string"}}}}`),
		ObjectType:  repository.ProjectObjectType,
		Level:       repository.PermissionLevelCreate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Created project " + out["id"] },
	})
}

type updateProjectInput struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	Status      *string     `json:"status"`
	TargetDate  *time.Time  `json:"target_date"`
	Members     []uuid.UUID `json:"members"`
}

func updateProjectTool() Tool {
	return NewQueriesTool("projects.update", func(ctx context.Context, env ToolEnv, in updateProjectInput) (map[string]string, error) {
		id, err := parseUuidArg(in.ID)
		if err != nil {
			return nil, err
		}
		name, ok := normalizeProjectName(in.Name)
		if !ok {
			return nil, ErrInvalidInput
		}
		existing, err := env.Queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
		if err != nil {
			return nil, err
		}
		status := existing.Status
		if in.Status != nil {
			if status, ok = normalizeProjectStatus(*in.Status); !ok {
				return nil, ErrInvalidInput
			}
		}
		description := existing.Description
		if in.Description != nil {
			description = *in.Description
		}
		targetDate := existing.TargetDate
		if in.TargetDate != nil {
			targetDate = pgtype.Timestamptz{Time: *in.TargetDate, Valid: true}
		}
		if in.Members != nil {
			if err := checkProjectMembers(ctx, env, in.Members); err != nil {
				return nil, err
			}
		}

		if err := env.Queries.UpdateProject(ctx, repository.UpdateProjectParams{
			ID:          existing.ID,
			WorkspaceID: existing.WorkspaceID,
			Name:        name,
			Description: description,
			Status:      status,
			TargetDate:  targetDate,
			UpdatedByID: pgtype.UUID{Bytes: env.Actor.UserID, Valid: true},
		}); err != nil {
			return nil, err
		}
		if in.Members != nil {
			if err := replaceProjectMembers(ctx, env.Queries, existing.ID, existing.WorkspaceID, in.Members); err != nil {
				return nil, err
			}
		}
		return map[string]string{"id": existing.ID.String()}, nil
	}, ToolOptions[updateProjectInput, map[string]string]{
		Description: "Update a project's name and optionally its description, status, target date or members.",
		Schema:      json.RawMessage(`{"type":"object","required":["id","name"],"properties":{"id":{"type":"string"},"name":{"type":"string"},"description":{"type":"string"},"status":{"type":"string","enum":["active","paused","completed","archived"]},"target_date":{"type":"string","description":"RFC3339"},"members":{"type":"array","items":{"type":"string"}}}}`),
		ObjectType:  repository.ProjectObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated project " + out["id"] },
	})
}

func deleteProjectTool() Tool {
	return NewQueriesTool("projects.delete", func(ctx context.Context, env ToolEnv, in getProjectInput) (map[string]string, error) {
		id, err := parseUuidArg(in.ID)
		if err != nil {
			return nil, err
		}
		if _, err := env.Queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
			return nil, err
		}
		// tasks outlive the project: drop the reference so kept tasks don't point at a deleted row
		if err := env.Queries.UnassignProjectFromTasks(ctx, repository.UnassignProjectFromTasksParams{
			ProjectID: pgtype.UUID{Bytes: id, Valid: true}, WorkspaceID: env.Actor.WorkspaceID,
		}); err != nil {
			return nil, err
		}
		if err := env.Queries.DeleteProject(ctx, repository.DeleteProjectParams{ID: id, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[getProjectInput, map[string]string]{
		Description: "Delete a project. Its tasks are kept and become unassigned. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`),
		ObjectType:  repository.ProjectObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Deleted project " + out["id"] },
	})
}

// ProjectWriteTools are the project writes a human has in the app.
func ProjectWriteTools() []Tool {
	return []Tool{
		createProjectTool(),
		updateProjectTool(),
		deleteProjectTool(),
	}
}
