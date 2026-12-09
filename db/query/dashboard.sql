-- name: CountFormsInWorkspace :many
select count(id), active from forms where workspace_id = $1 and deleted = false group by active;

-- name: CountUsersInWorkspace :one
select count(user_id) from users_workspaces_relation where workspace_id = $1 and deleted = false;

-- name: GetWorkspaceOnboardingCounts :one
select
	(select count(*) from users_workspaces_relation where users_workspaces_relation.workspace_id = $1 and users_workspaces_relation.deleted = false) as members,
	(select count(*) from workspace_invites where workspace_invites.workspace_id = $1) as pending_invites,
	(select count(*) from forms where forms.workspace_id = $1 and forms.deleted = false) as forms;

-- name: ListWorkspaceFormTimes :many
select id, created_at, first_viewed_at from forms where workspace_id = $1 and deleted = false;
