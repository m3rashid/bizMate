-- name: CreateNotification :one
insert into notifications (
	id,
	workspace_id,
	user_id,
	category,
	title,
	body,
	link,
	entity_id,
	subject_id,
	in_app,
	emailed_at
) values (
	$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
	case when sqlc.arg(pending_email)::boolean then null else CURRENT_TIMESTAMP end
) returning *;

-- name: ListNotifications :many
select * from notifications
where user_id = $1 and workspace_id = $2 and in_app = true
	and (sqlc.narg('category')::text is null or category = sqlc.narg('category'))
order by created_at desc, id desc
limit $3 offset $4;

-- name: CountNotifications :one
select count(*) from notifications
where user_id = $1 and workspace_id = $2 and in_app = true
	and (sqlc.narg('category')::text is null or category = sqlc.narg('category'));

-- name: CountUnreadNotifications :one
select count(*) from notifications
where user_id = $1 and workspace_id = $2 and in_app = true and read_at is null;

-- name: MarkNotificationRead :execrows
update notifications set read_at = CURRENT_TIMESTAMP
where id = $1 and user_id = $2 and workspace_id = $3 and read_at is null;

-- name: MarkAllNotificationsRead :exec
update notifications set read_at = CURRENT_TIMESTAMP
where user_id = $1 and workspace_id = $2 and read_at is null;

-- name: GetNotificationPreferences :many
select * from notification_preferences where user_id = $1 and workspace_id = $2;

-- name: UpsertNotificationPreference :exec
insert into notification_preferences (user_id, workspace_id, category, in_app, email)
values ($1, $2, $3, $4, $5)
on conflict (user_id, workspace_id, category) do update set in_app = excluded.in_app, email = excluded.email;

-- name: GetPendingEmailNotificationsForUserForUpdate :many
-- claims the rows for one digest: a second instance skips what is locked
select * from notifications
where user_id = $1 and workspace_id = $2 and emailed_at is null
order by created_at asc
limit 100
for update skip locked;

-- name: ListUsersWithPendingEmailNotifications :many
select distinct user_id, workspace_id from notifications where emailed_at is null;

-- name: MarkNotificationsEmailed :exec
update notifications set emailed_at = CURRENT_TIMESTAMP where id = any(sqlc.arg('ids')::uuid[]);

-- name: CountRecentFormResponseNotifications :one
select count(*) from notifications
where user_id = $1 and workspace_id = $2 and entity_id = $3 and category = $4 and created_at >= $5;

-- name: DeleteNotificationsForUserInWorkspace :exec
delete from notifications where user_id = $1 and workspace_id = $2;

-- name: DeleteNotificationPreferencesForUserInWorkspace :exec
delete from notification_preferences where user_id = $1 and workspace_id = $2;
