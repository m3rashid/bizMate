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
-- a denied call returns no row and leaves the bucket untouched, so a retry
-- storm cannot drive it negative and extend the lockout
where least(
      sqlc.arg(burst)::float8,
      agent_rate_buckets.tokens::float8
        + extract(epoch from (now() - agent_rate_buckets.updated_at))::float8 * sqlc.arg(refill)::float8
    ) >= 1
returning tokens;

-- name: DeleteStaleRateLimitBuckets :execrows
delete from agent_rate_buckets where ctid in (
  select old.ctid from agent_rate_buckets old where old.updated_at < $1 limit $2
);
