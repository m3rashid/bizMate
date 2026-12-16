-- name: InsertFormResponse :one
insert into form_responses (
  id,
  legacy_mongo_id,
  form_id,
  workspace_id,
  created_by_id,
  created_at,
  deleted,
  device_ip,
  single_response_user_id,
  single_response_email,
  answers,
  answers_hash,
  duplicate_of,
  status,
  assignee_id,
  notes
) values (
  sqlc.arg('id'),
  sqlc.narg('legacy_mongo_id'),
  sqlc.arg('form_id'),
  sqlc.arg('workspace_id'),
  sqlc.arg('created_by_id'),
  coalesce(sqlc.narg('created_at')::timestamptz, CURRENT_TIMESTAMP),
  coalesce(sqlc.narg('deleted')::boolean, false),
  sqlc.narg('device_ip'),
  sqlc.narg('single_response_user_id'),
  sqlc.narg('single_response_email'),
  sqlc.arg('answers'),
  sqlc.narg('answers_hash'),
  sqlc.narg('duplicate_of'),
  sqlc.arg('status'),
  sqlc.narg('assignee_id'),
  sqlc.arg('notes')
) returning *;

-- name: GetFormResponseRowById :one
select * from form_responses
where id = sqlc.arg('id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: GetFormResponseRowByLegacyId :one
select * from form_responses
where legacy_mongo_id = sqlc.arg('legacy_mongo_id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: ListFormResponsesPage :many
select * from form_responses
where form_id = sqlc.arg('form_id')
  and workspace_id = sqlc.arg('workspace_id')
  and deleted = false
  and (sqlc.narg('created_from')::timestamptz is null or created_at >= sqlc.narg('created_from'))
  and (sqlc.narg('created_to')::timestamptz is null or created_at <= sqlc.narg('created_to'))
  and (sqlc.narg('status')::text is null or status = sqlc.narg('status'))
  and (not sqlc.arg('only_unassigned')::boolean or assignee_id is null)
  and (sqlc.narg('assignee_id')::uuid is null or assignee_id = sqlc.narg('assignee_id'))
  and (
    sqlc.narg('search')::text is null
    or exists (
      select 1 from jsonb_each_text(form_responses.answers) as answer
      where answer.key = any(sqlc.arg('search_fields')::text[])
        and answer.value ilike '%' || sqlc.narg('search') || '%'
    )
  )
order by created_at desc, id desc
limit sqlc.arg('limit') offset sqlc.arg('offset');

-- name: CountFormResponsesByFilter :one
select count(*) from form_responses
where form_id = sqlc.arg('form_id')
  and workspace_id = sqlc.arg('workspace_id')
  and deleted = false
  and (sqlc.narg('created_from')::timestamptz is null or created_at >= sqlc.narg('created_from'))
  and (sqlc.narg('created_to')::timestamptz is null or created_at <= sqlc.narg('created_to'))
  and (sqlc.narg('status')::text is null or status = sqlc.narg('status'))
  and (not sqlc.arg('only_unassigned')::boolean or assignee_id is null)
  and (sqlc.narg('assignee_id')::uuid is null or assignee_id = sqlc.narg('assignee_id'))
  and (
    sqlc.narg('search')::text is null
    or exists (
      select 1 from jsonb_each_text(form_responses.answers) as answer
      where answer.key = any(sqlc.arg('search_fields')::text[])
        and answer.value ilike '%' || sqlc.narg('search') || '%'
    )
  );

-- name: CountFormResponsesByForm :one
select count(*) from form_responses
where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: CountFormResponsesByUser :one
select count(*) from form_responses
where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id')
  and created_by_id = sqlc.arg('created_by_id') and deleted = false;

-- name: ListAllFormResponses :many
-- keyset page: exports walk a whole form without holding it in memory
select * from form_responses
where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false
  and (created_at, id) > (sqlc.arg('after_created_at')::timestamptz, sqlc.arg('after_id')::uuid)
order by created_at asc, id asc
limit sqlc.arg('page_limit');

-- name: GroupFormResponsesByDay :many
select to_char(created_at at time zone sqlc.arg('timezone')::text, 'YYYY-MM-DD') as day, count(*) as count
from form_responses
where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false
group by day
order by day;

-- name: FindFormResponseRowByAnswersHash :one
select * from form_responses
where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id')
  and answers_hash = sqlc.arg('answers_hash') and deleted = false
order by created_at desc
limit 1;

-- name: FindLatestFormResponseRowForUser :one
select * from form_responses
where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id')
  and created_by_id = sqlc.arg('created_by_id') and deleted = false
order by created_at desc
limit 1;

-- name: SetFormResponseAnswers :execrows
update form_responses
set answers = sqlc.arg('answers'),
    answers_hash = sqlc.arg('answers_hash'),
    single_response_email = coalesce(sqlc.narg('single_response_email'), single_response_email),
    updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg('id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: AppendFormResponseNote :execrows
update form_responses
set notes = notes || sqlc.arg('note')::jsonb, updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg('id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: RemoveFormResponseNote :one
update form_responses
set notes = coalesce(
    (select jsonb_agg(note) from jsonb_array_elements(notes) as note where note->>'id' <> sqlc.arg('note_id')::text),
    '[]'::jsonb
  ),
  updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg('id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false
  and exists (select 1 from jsonb_array_elements(notes) as note where note->>'id' = sqlc.arg('note_id')::text)
returning id;

-- name: SetFormResponseMetadata :execrows
update form_responses
set status = coalesce(sqlc.narg('status')::text, status),
    assignee_id = case
      when sqlc.arg('clear_assignee')::boolean then null
      else coalesce(sqlc.narg('assignee_id')::uuid, assignee_id)
    end,
    updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg('id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: SoftDeleteFormResponse :execrows
update form_responses
set deleted = true, updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg('id') and form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id') and deleted = false;

-- name: PurgeFormResponsesByForm :exec
delete from form_responses where form_id = sqlc.arg('form_id') and workspace_id = sqlc.arg('workspace_id');

-- name: PurgeFormResponsesByWorkspace :exec
delete from form_responses where workspace_id = sqlc.arg('workspace_id');
