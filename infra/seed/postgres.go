package main

import (
	"context"
	"encoding/json"
	"fmt"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// seedPostgres loads the dataset in two ways:
//
//   - the known fixtures (actors, workspace #1, its roles, grants and invites)
//     go through the same repository queries the API uses, so they cannot
//     drift from what registration/create-workspace/invite actually create;
//   - everything else goes in with COPY, which is what makes 500× fast.
func seedPostgres(ctx context.Context, pool *pgxpool.Pool, ds *dataset) error {
	queries := repository.New(pool)
	workspace := ds.Workspaces[0]

	for _, user := range ds.ActorUsers {
		if _, err := queries.CreateUser(ctx, repository.CreateUserParams{
			ID:            user.ID,
			Email:         user.Email,
			Password:      ds.PasswordHash,
			Name:          user.Name,
			Provider:      repository.PROVIDER_CREDENTIALS,
			Phone:         user.Phone,
			Locale:        "en",
			EmailVerified: true,
		}); err != nil {
			return fmt.Errorf("create actor %s: %w", user.Email, err)
		}
	}

	fillerRows := make([][]any, 0, len(ds.FillerUsers))
	for _, user := range ds.FillerUsers {
		fillerRows = append(fillerRows, []any{
			user.ID, user.Name, user.Email, user.Phone, "", repository.PROVIDER_CREDENTIALS,
			ds.PasswordHash, "", "en", true,
		})
	}
	if err := copyRows(ctx, pool, "users", []string{
		"id", "name", "email", "phone", "avatar", "provider", "password", "refresh_token", "locale", "email_verified",
	}, fillerRows); err != nil {
		return err
	}

	// workspace #1, exactly like createWorkspace builds it
	description := workspace.Description
	if _, err := queries.CreateWorkspace(ctx, repository.CreateWorkspaceParams{
		ID:          workspace.ID,
		Name:        workspace.Name,
		Color:       workspace.Color,
		Description: &description,
		CreatedByID: workspace.CreatedBy,
	}); err != nil {
		return fmt.Errorf("create known workspace: %w", err)
	}

	fixtureMembers := map[[2]uuid.UUID]bool{}
	for _, key := range []string{"owner", "admin", "member", "viewer"} {
		user := ds.Actors[key]
		fixtureMembers[[2]uuid.UUID{user.ID, workspace.ID}] = true
		if err := queries.AddUserToWorkspace(ctx, repository.AddUserToWorkspaceParams{
			UserID:      user.ID,
			WorkspaceID: workspace.ID,
		}); err != nil {
			return fmt.Errorf("add actor %s to workspace: %w", user.Email, err)
		}
	}

	if err := queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID:          ds.BarePermissions[0].ID,
		UserID:      ds.Actors["owner"].ID,
		WorkspaceID: workspace.ID,
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelAdmin,
	}); err != nil {
		return fmt.Errorf("grant owner workspace admin: %w", err)
	}

	for _, role := range ds.Roles {
		if role.WorkspaceID != workspace.ID {
			continue
		}
		roleDescription := role.Description
		if err := queries.CreateRole(ctx, repository.CreateRoleParams{
			ID:          role.ID,
			Name:        role.Name,
			Description: &roleDescription,
			Permissions: role.Permissions,
			WorkspaceID: role.WorkspaceID,
			CreatedByID: role.CreatedByID,
		}); err != nil {
			return fmt.Errorf("create role %s: %w", role.Name, err)
		}
	}

	for _, invite := range ds.Invites {
		if err := queries.CreateWorkspaceInvite(ctx, repository.CreateWorkspaceInviteParams{
			ID:          invite.ID,
			WorkspaceID: invite.WorkspaceID,
			Email:       invite.Email,
			CreatedByID: invite.CreatedByID,
		}); err != nil {
			return fmt.Errorf("create invite for %s: %w", invite.Email, err)
		}
	}

	// bulk rows below: workspace #1 and its fixture rows are already in

	rows := make([][]any, 0, len(ds.Workspaces))
	for _, ws := range ds.Workspaces[1:] {
		rows = append(rows, []any{ws.ID, ws.Name, ws.Description, ws.Color, ws.CreatedBy})
	}
	if err := copyRows(ctx, pool, "workspaces", []string{
		"id", "name", "description", "color", "created_by_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, member := range ds.Members {
		if fixtureMembers[[2]uuid.UUID{member.UserID, member.WorkspaceID}] {
			continue
		}
		rows = append(rows, []any{member.UserID, member.WorkspaceID, false})
	}
	if err := copyRows(ctx, pool, "users_workspaces_relation", []string{
		"user_id", "workspace_id", "deleted",
	}, rows); err != nil {
		return err
	}

	// members must exist before the role-assignment FKs check them
	for _, assignment := range ds.RoleAssignments {
		if assignment.WorkspaceID != workspace.ID {
			continue
		}
		affected, err := queries.AddUserToRole(ctx, repository.AddUserToRoleParams{
			RoleID:      assignment.RoleID,
			UserID:      assignment.UserID,
			WorkspaceID: assignment.WorkspaceID,
		})
		if err != nil {
			return fmt.Errorf("assign role: %w", err)
		}
		if affected == 0 {
			return fmt.Errorf("assign role: no rows for role %s user %s", assignment.RoleID, assignment.UserID)
		}
	}

	rows = rows[:0]
	for _, role := range ds.Roles {
		if role.WorkspaceID == workspace.ID {
			continue
		}
		rows = append(rows, []any{
			role.ID, role.Name, role.Description, mustJSON(role.Permissions), role.WorkspaceID, role.CreatedByID,
		})
	}
	if err := copyRows(ctx, pool, "roles", []string{
		"id", "name", "description", "permissions", "workspace_id", "created_by_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, assignment := range ds.RoleAssignments {
		if assignment.WorkspaceID == workspace.ID {
			continue
		}
		rows = append(rows, []any{assignment.RoleID, assignment.UserID, assignment.WorkspaceID})
	}
	if err := copyRows(ctx, pool, "roles_users_relation", []string{
		"role_id", "user_id", "workspace_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, permission := range ds.BarePermissions {
		if permission.WorkspaceID == workspace.ID {
			continue
		}
		rows = append(rows, []any{
			permission.ID, permission.ObjectType, permission.ObjectID,
			permission.UserID, permission.WorkspaceID, permission.Level,
		})
	}
	if err := copyRows(ctx, pool, "bare_permissions", []string{
		"id", "object_type", "object_id", "user_id", "workspace_id", "level",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, project := range ds.Projects {
		rows = append(rows, []any{
			project.ID, project.WorkspaceID, project.Name, project.Description,
			project.Status, project.CreatedByID,
		})
	}
	if err := copyRows(ctx, pool, "projects", []string{
		"id", "workspace_id", "name", "description", "status", "created_by_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, task := range ds.Tasks {
		var projectID any
		if task.ProjectID != nil {
			projectID = *task.ProjectID
		}
		var dueDate any
		if task.DueDate != nil {
			dueDate = *task.DueDate
		}
		rows = append(rows, []any{
			task.ID, task.WorkspaceID, projectID, task.Title, task.Description,
			task.Status, task.Priority, dueDate, task.CreatedByID,
		})
	}
	if err := copyRows(ctx, pool, "tasks", []string{
		"id", "workspace_id", "project_id", "title", "description", "status",
		"priority", "due_date", "created_by_id",
	}, rows); err != nil {
		return err
	}

	// assignees FK to users_workspaces_relation, so memberships must be in
	rows = rows[:0]
	for _, assignee := range ds.TaskAssignees {
		rows = append(rows, []any{assignee.TaskID, assignee.UserID, assignee.WorkspaceID})
	}
	if err := copyRows(ctx, pool, "task_assignees", []string{
		"task_id", "user_id", "workspace_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, wf := range ds.Workflows {
		rows = append(rows, []any{
			wf.ID, wf.WorkspaceID, wf.Name, wf.Description, wf.Enabled,
			wf.TriggerType, mustJSON(wf.TriggerConfig), mustJSON(wf.Conditions),
			mustJSON(wf.Actions), wf.CreatedByID,
		})
	}
	if err := copyRows(ctx, pool, "workflows", []string{
		"id", "workspace_id", "name", "description", "enabled", "trigger_type",
		"trigger_config", "conditions", "actions", "created_by_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, form := range ds.Forms {
		rows = append(rows, []any{
			form.ID, form.WorkspaceID, form.CreatedByID, form.Title, form.Description,
			mustJSON(form.Body), form.Active, "Submit", "Cancel", false, true, false,
		})
	}
	if err := copyRows(ctx, pool, "forms", []string{
		"id", "workspace_id", "created_by_id", "title", "description", "form_body",
		"active", "submit_text", "cancel_text", "send_response_email",
		"allow_anonymous_responses", "allow_multiple_responses",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, event := range ds.CalendarEvents {
		rows = append(rows, []any{
			event.ID, event.Name, event.IsPrivate, event.Start, event.End,
			nil, event.Description, event.CreatedByID, event.WorkspaceID,
		})
	}
	if err := copyRows(ctx, pool, "calendar_event", []string{
		"id", "name", "is_private", "start_time", "end_time", "recurrence_rule",
		"description", "created_by_id", "workspace_id",
	}, rows); err != nil {
		return err
	}

	rows = rows[:0]
	for _, participant := range ds.CalendarParticipants {
		rows = append(rows, []any{participant.UserID, participant.EventID})
	}
	return copyRows(ctx, pool, "calendar_event_participants", []string{"user_id", "event_id"}, rows)
}

func copyRows(ctx context.Context, pool *pgxpool.Pool, table string, columns []string, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{table}, columns, pgx.CopyFromRows(rows)); err != nil {
		return fmt.Errorf("copy %s: %w", table, err)
	}
	return nil
}

func mustJSON(value any) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("marshal seed value: %v", err))
	}
	return encoded
}
