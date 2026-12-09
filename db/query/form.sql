-- name: CreateForm :exec
insert into forms (
	id,
	workspace_id,
	created_by_id,
	title,
	description,
	active,
	send_response_email,
	allow_anonymous_responses,
	allow_multiple_responses,
	submit_text,
	cancel_text,
	form_body
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: GetFormById :one
select * from forms where id = $1 and workspace_id = $2 and deleted = false;

-- name: PaginateForms :many
select
	id,
	created_at,
	workspace_id,
	created_by_id,
	title,
	active,
	description,
	send_response_email,
	allow_anonymous_responses,
	allow_multiple_responses,
	submit_text,
	cancel_text
from forms where workspace_id = $1 and deleted = false order by id desc limit $2 offset $3;

-- name: GetFormsCount :one
select count(id) from forms where workspace_id = $1 and deleted = false;

-- name: UpdateForm :exec
update forms set
	title = $3,
	description = $4,
	active = $5,
	send_response_email = $6,
	allow_anonymous_responses = $7,
	allow_multiple_responses = $8,
	submit_text = $9,
	cancel_text = $10
where id = $1 and workspace_id = $2 and deleted = false;

-- name: UpdateFormBody :exec
update forms set form_body = $3 where id = $1 and workspace_id = $2 and deleted = false;

-- name: DeleteForm :exec
update forms set deleted = true where id = $1 and workspace_id = $2;

-- name: DeleteWorkspaceForms :exec
update forms set deleted = true, active = false where workspace_id = $1 and deleted = false;

-- name: RecordFormFirstView :exec
update forms set first_viewed_at = CURRENT_TIMESTAMP
where id = $1 and workspace_id = $2 and first_viewed_at is null;
