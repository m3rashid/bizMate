-- name: CreateAsset :one
insert into assets (
	id,
	workspace_id,
	created_by_id,
	form_id,
	object_key,
	name,
	content_type,
	size,
	expires_at
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9) returning *;

-- name: GetAsset :one
select * from assets where id = $1 and workspace_id = $2;

-- name: GetAssetForForm :one
select * from assets where id = $1 and workspace_id = $2 and form_id = $3;

-- name: AttachAsset :exec
update assets set expires_at = null where id = $1 and workspace_id = $2;

-- name: ExtendAssetsExpiry :exec
update assets set expires_at = sqlc.arg(expires_at)
where workspace_id = sqlc.arg(workspace_id)
	and form_id = sqlc.arg(form_id)
	and id = any(sqlc.arg(ids)::uuid[])
	and expires_at is not null;

-- name: ListAssetsByFormId :many
select * from assets where form_id = $1 and workspace_id = $2 order by created_at asc;

-- one hour of grace after expiry: a submission that validated the asset just
-- before it expired still gets to attach it
-- name: ListExpiredAssets :many
select * from assets where expires_at is not null and expires_at < now() - interval '1 hour' order by expires_at asc limit sqlc.arg(limit_count)::int;

-- name: DeleteExpiredAsset :one
delete from assets where id = $1 and expires_at is not null and expires_at < now() - interval '1 hour' returning *;

-- name: DeleteAsset :exec
delete from assets where id = $1 and workspace_id = $2;

-- name: DeleteAssetsByIds :exec
delete from assets where workspace_id = sqlc.arg(workspace_id) and id = any(sqlc.arg(ids)::uuid[]);
