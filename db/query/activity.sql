-- name: InsertActivityLog :exec
insert into activity_logs (id, time, user_email, log_level, workspace_id, object_type, code, data)
values ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListWorkspaceActivity :many
select * from activity_logs
where workspace_id = sqlc.arg('workspace_id')
  and (sqlc.narg('user_email')::text is null or user_email = sqlc.narg('user_email')::text)
  and (sqlc.narg('object_type')::text is null or object_type = sqlc.narg('object_type')::text)
  and (sqlc.narg('log_level')::int is null or log_level = sqlc.narg('log_level')::int)
  and (sqlc.narg('code')::text is null or code = sqlc.narg('code')::text)
  and (sqlc.narg('codes')::text[] is null or code = any(sqlc.narg('codes')::text[]))
  and (sqlc.narg('agent_id')::text is null or data->>'agent_id' = sqlc.narg('agent_id')::text)
  and (sqlc.narg('from_time')::timestamptz is null or time >= sqlc.narg('from_time')::timestamptz)
  and (sqlc.narg('to_time')::timestamptz is null or time <= sqlc.narg('to_time')::timestamptz)
order by time desc
limit sqlc.arg('page_limit') offset sqlc.arg('page_offset');

-- name: CountWorkspaceActivity :one
select count(*) from activity_logs
where workspace_id = sqlc.arg('workspace_id')
  and (sqlc.narg('user_email')::text is null or user_email = sqlc.narg('user_email')::text)
  and (sqlc.narg('object_type')::text is null or object_type = sqlc.narg('object_type')::text)
  and (sqlc.narg('log_level')::int is null or log_level = sqlc.narg('log_level')::int)
  and (sqlc.narg('code')::text is null or code = sqlc.narg('code')::text)
  and (sqlc.narg('codes')::text[] is null or code = any(sqlc.narg('codes')::text[]))
  and (sqlc.narg('agent_id')::text is null or data->>'agent_id' = sqlc.narg('agent_id')::text)
  and (sqlc.narg('from_time')::timestamptz is null or time >= sqlc.narg('from_time')::timestamptz)
  and (sqlc.narg('to_time')::timestamptz is null or time <= sqlc.narg('to_time')::timestamptz);

-- name: ExportWorkspaceActivity :many
select * from activity_logs
where workspace_id = sqlc.arg('workspace_id')
  and (sqlc.narg('user_email')::text is null or user_email = sqlc.narg('user_email')::text)
  and (sqlc.narg('object_type')::text is null or object_type = sqlc.narg('object_type')::text)
  and (sqlc.narg('log_level')::int is null or log_level = sqlc.narg('log_level')::int)
  and (sqlc.narg('code')::text is null or code = sqlc.narg('code')::text)
  and (sqlc.narg('codes')::text[] is null or code = any(sqlc.narg('codes')::text[]))
  and (sqlc.narg('agent_id')::text is null or data->>'agent_id' = sqlc.narg('agent_id')::text)
  and (sqlc.narg('from_time')::timestamptz is null or time >= sqlc.narg('from_time')::timestamptz)
  and (sqlc.narg('to_time')::timestamptz is null or time <= sqlc.narg('to_time')::timestamptz)
order by time desc
limit sqlc.arg('page_limit');

-- name: ListSingleUserActivity :many
select * from activity_logs
where workspace_id = $1 and user_email = $2
order by time desc
limit $3 offset $4;

-- name: CountSingleUserActivity :one
select count(*) from activity_logs where workspace_id = $1 and user_email = $2;

-- name: ListUserActivity :many
select * from activity_logs
where user_email = sqlc.arg('user_email')
  and (sqlc.narg('object_type')::text is null or object_type = sqlc.narg('object_type')::text)
  and (sqlc.narg('log_level')::int is null or log_level = sqlc.narg('log_level')::int)
  and (sqlc.narg('code')::text is null or code = sqlc.narg('code')::text)
  and (sqlc.narg('codes')::text[] is null or code = any(sqlc.narg('codes')::text[]))
  and (sqlc.narg('agent_id')::text is null or data->>'agent_id' = sqlc.narg('agent_id')::text)
  and (sqlc.narg('from_time')::timestamptz is null or time >= sqlc.narg('from_time')::timestamptz)
  and (sqlc.narg('to_time')::timestamptz is null or time <= sqlc.narg('to_time')::timestamptz)
order by time desc
limit sqlc.arg('page_limit') offset sqlc.arg('page_offset');

-- name: CountUserActivity :one
select count(*) from activity_logs
where user_email = sqlc.arg('user_email')
  and (sqlc.narg('object_type')::text is null or object_type = sqlc.narg('object_type')::text)
  and (sqlc.narg('log_level')::int is null or log_level = sqlc.narg('log_level')::int)
  and (sqlc.narg('code')::text is null or code = sqlc.narg('code')::text)
  and (sqlc.narg('codes')::text[] is null or code = any(sqlc.narg('codes')::text[]))
  and (sqlc.narg('agent_id')::text is null or data->>'agent_id' = sqlc.narg('agent_id')::text)
  and (sqlc.narg('from_time')::timestamptz is null or time >= sqlc.narg('from_time')::timestamptz)
  and (sqlc.narg('to_time')::timestamptz is null or time <= sqlc.narg('to_time')::timestamptz);

-- name: UpdateActivityUserEmail :exec
update activity_logs set user_email = $2 where user_email = $1;
