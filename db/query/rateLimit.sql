-- name: TakeRateLimitToken :one
insert into agent_rate_buckets (user_id, workspace_id, tokens)
values ($1, $2, sqlc.arg(burst)::float8 - 1)
on conflict (user_id, workspace_id) do update
set tokens = least(
      sqlc.arg(burst)::float8,
      agent_rate_buckets.tokens::float8
        + extract(epoch from (now() - agent_rate_buckets.updated_at))::float8 * sqlc.arg(refill)::float8
    ) - 1,
    updated_at = now()
returning tokens;

-- name: DeleteStaleRateLimitBuckets :execrows
delete from agent_rate_buckets where updated_at < $1;
