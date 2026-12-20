-- name: UpsertFormView :exec
insert into form_views (id, form_id, workspace_id, viewer_key, source, device, first_viewed_at, last_viewed_at)
values (sqlc.arg('id'), sqlc.arg('form_id'), sqlc.arg('workspace_id'), sqlc.arg('viewer_key'), sqlc.arg('source'), sqlc.arg('device'), CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
on conflict (form_id, viewer_key)
do update set workspace_id = excluded.workspace_id, last_viewed_at = CURRENT_TIMESTAMP;

-- name: CountFormViews :one
select count(*) from form_views where form_id = $1 and workspace_id = $2;

-- name: CountFormViewsBySource :many
select source, count(*) as count from form_views
where form_id = $1 and workspace_id = $2
group by source;

-- name: CountFormViewsByDevice :many
select device, count(*) as count from form_views
where form_id = $1 and workspace_id = $2
group by device;

-- name: DeleteFormViewsByForm :exec
delete from form_views where form_id = $1;

-- name: DeleteFormViewsByWorkspace :exec
delete from form_views where workspace_id = $1;
