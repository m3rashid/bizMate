-- name: GetFormDraft :one
select * from form_drafts
where form_id = $1 and workspace_id = $2 and draft_key = $3;

-- name: UpsertFormDraft :exec
insert into form_drafts (id, form_id, workspace_id, draft_key, response, updated_at)
values (sqlc.arg('id'), sqlc.arg('form_id'), sqlc.arg('workspace_id'), sqlc.arg('draft_key'), sqlc.arg('response'), CURRENT_TIMESTAMP)
on conflict (form_id, workspace_id, draft_key)
do update set response = excluded.response, updated_at = CURRENT_TIMESTAMP;

-- name: DeleteFormDraft :exec
delete from form_drafts
where form_id = $1 and workspace_id = $2 and draft_key = $3;

-- name: DeleteFormDraftsByForm :exec
delete from form_drafts where form_id = $1 and workspace_id = $2;

-- name: DeleteFormDraftsByWorkspace :exec
delete from form_drafts where workspace_id = $1;
