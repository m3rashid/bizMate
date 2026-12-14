-- name: EnqueueEmail :one
insert into email_outbox (id, to_address, subject, body_text, body_html)
values ($1, $2, $3, $4, $5)
returning *;

-- name: ClaimDueEmails :many
update email_outbox
set attempts = attempts + 1,
    next_attempt_at = CURRENT_TIMESTAMP + interval '10 minutes'
where id in (
  select id from email_outbox
  where status = 'pending' and next_attempt_at <= CURRENT_TIMESTAMP
  order by next_attempt_at
  limit $1
  for update skip locked
)
returning *;

-- name: MarkEmailSent :exec
update email_outbox
set status = 'sent', sent_at = CURRENT_TIMESTAMP, last_error = null
where id = $1;

-- name: RescheduleEmail :exec
update email_outbox
set last_error = $2,
    status = case when attempts >= sqlc.arg(max_attempts)::int then 'failed' else 'pending' end,
    next_attempt_at = CURRENT_TIMESTAMP + (sqlc.arg(delay_seconds)::int * interval '1 second')
where id = $1;

-- name: CountPendingEmails :one
select count(*) from email_outbox where status = 'pending';
