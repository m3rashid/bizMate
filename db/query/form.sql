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
	form_body,
	logo_url,
	primary_color,
	thank_you_message,
	redirect_url,
	max_responses,
	closes_at,
	one_response_per_email,
	allow_response_update
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20);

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
	cancel_text,
	logo_url,
	primary_color,
	thank_you_message,
	redirect_url,
	max_responses,
	closes_at,
	one_response_per_email,
	allow_response_update
from forms where workspace_id = $1 and deleted = false
	and (sqlc.narg('search')::text is null or title ilike '%' || sqlc.narg('search') || '%')
	and (sqlc.narg('active')::boolean is null or active = sqlc.narg('active'))
order by id desc limit $2 offset $3;

-- name: GetFormsCount :one
select count(id) from forms where workspace_id = $1 and deleted = false
	and (sqlc.narg('search')::text is null or title ilike '%' || sqlc.narg('search') || '%')
	and (sqlc.narg('active')::boolean is null or active = sqlc.narg('active'));

-- name: UpdateForm :exec
update forms set
	title = $3,
	description = $4,
	active = coalesce($5, active),
	send_response_email = coalesce($6, send_response_email),
	allow_anonymous_responses = coalesce($7, allow_anonymous_responses),
	allow_multiple_responses = coalesce($8, allow_multiple_responses),
	submit_text = $9,
	cancel_text = $10,
	logo_url = $11,
	primary_color = $12,
	thank_you_message = $13,
	redirect_url = $14,
	max_responses = $15,
	closes_at = $16,
	one_response_per_email = $17,
	allow_response_update = $18,
	notification_rules = $19
where id = $1 and workspace_id = $2 and deleted = false;

-- name: UpdateFormBody :exec
update forms set
	form_body = $3,
	submit_text = coalesce($4, submit_text),
	cancel_text = coalesce($5, cancel_text)
where id = $1 and workspace_id = $2 and deleted = false;

-- name: DeleteForm :exec
update forms set deleted = true where id = $1 and workspace_id = $2;

-- name: DeleteWorkspaceForms :exec
update forms set deleted = true, active = false where workspace_id = $1 and deleted = false;
