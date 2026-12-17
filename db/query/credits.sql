-- name: InsertPoolAccount :exec
insert into credit_accounts (id, workspace_id, user_id, kind, period_start, "limit")
values ($1, $2, null, 'pool', $3, $4)
on conflict (workspace_id, kind, period_start) where user_id is null do nothing;

-- name: GetPoolAccount :one
select * from credit_accounts
where workspace_id = $1 and kind = 'pool' and period_start = $2 and user_id is null;

-- name: InsertAllowanceAccount :exec
insert into credit_accounts (id, workspace_id, user_id, kind, period_start, "limit")
values ($1, $2, $3, 'allowance', $4, $5)
on conflict (workspace_id, user_id, kind, period_start) where user_id is not null do nothing;

-- name: GetAllowanceAccount :one
select * from credit_accounts
where workspace_id = $1 and user_id = $2 and kind = 'allowance' and period_start = $3;

-- name: InsertBackgroundAccount :exec
insert into credit_accounts (id, workspace_id, user_id, kind, period_start, "limit")
values ($1, $2, null, 'background', $3, $4)
on conflict (workspace_id, kind, period_start) where user_id is null do nothing;

-- name: GetBackgroundAccount :one
select * from credit_accounts
where workspace_id = $1 and kind = 'background' and period_start = $2 and user_id is null;

-- name: LockCreditLedgerEntriesForStep :many
select * from credit_ledger where step_id = $1 for update;

-- name: GetCreditAccountForUpdate :one
select * from credit_accounts where id = $1 for update;

-- name: ListOpenReservations :many
select cl.* from credit_ledger cl
where cl.kind = 'reserve'
  and cl.created_at < $1
  and not exists (
    select 1 from credit_ledger f
    where f.step_id = cl.step_id and f.account_id = cl.account_id and f.kind in ('settle', 'refund')
  )
order by cl.created_at
limit $2;

-- name: LockCreditAccounts :many
select * from credit_accounts where id = any(sqlc.arg(ids)::uuid[]) order by id for update;

-- name: ReserveCreditAccount :one
update credit_accounts set reserved = reserved + sqlc.arg(amount)
where id = sqlc.arg(id) and used + reserved + sqlc.arg(amount) <= "limit"
returning *;

-- name: SettleCreditAccount :exec
update credit_accounts
set reserved = reserved - sqlc.arg(reserved_amount), used = used + sqlc.arg(used_amount)
where id = sqlc.arg(id);

-- name: RefundCreditAccount :exec
update credit_accounts set reserved = reserved - sqlc.arg(reserved_amount)
where id = sqlc.arg(id);

-- name: InsertCreditLedgerEntry :one
insert into credit_ledger (id, step_id, account_id, run_id, action_id, kind, reserved_delta, used_delta)
values ($1, $2, $3, $4, $5, $6, $7, $8)
returning *;

-- name: ListReserveLedgerEntries :many
select * from credit_ledger where step_id = $1 and kind = 'reserve' order by account_id;

-- name: HasFinalLedgerEntry :one
select exists(select 1 from credit_ledger where step_id = $1 and kind in ('settle', 'refund')) as done;

-- name: ListCreditAccounts :many
select * from credit_accounts;

-- name: ListCreditLedgerTotals :many
select account_id, sum(reserved_delta)::bigint as reserved_delta, sum(used_delta)::bigint as used_delta
from credit_ledger group by account_id;

-- name: GetUserAllowance :one
select * from user_allowances where workspace_id = $1 and user_id = $2 and period_start = $3;

-- name: UpsertUserAllowance :one
insert into user_allowances (workspace_id, user_id, period_start, "limit")
values ($1, $2, $3, $4)
on conflict (workspace_id, user_id, period_start) do update set "limit" = excluded."limit"
returning *;

-- name: ListAllowanceAccountsForWorkspace :many
select ca.id, ca.user_id, ca."limit", ca.reserved, ca.used, u.name as user_name, u.email as user_email
from credit_accounts ca
join users u on u.id = ca.user_id
where ca.workspace_id = $1 and ca.period_start = $2 and ca.kind = 'allowance'
order by u.name;

-- name: UpdateAllowanceAccountLimit :exec
update credit_accounts set "limit" = $3
where workspace_id = $1 and user_id = $2 and kind = 'allowance' and period_start = $4;

-- name: UpdateWorkspaceAccountLimit :exec
update credit_accounts set "limit" = $3
where workspace_id = $1 and kind = $2 and period_start = $4 and user_id is null;

-- name: SyncDefaultAllowanceLimits :exec
-- allowances without an explicit per-user override follow the pool limit; the guard keeps the account invariant
update credit_accounts ca set "limit" = sqlc.arg(new_limit)
where ca.workspace_id = sqlc.arg(workspace_id) and ca.period_start = sqlc.arg(period_start) and ca.kind = 'allowance'
	and ca.reserved + ca.used <= sqlc.arg(new_limit)
	and not exists (
		select 1 from user_allowances ua
		where ua.workspace_id = ca.workspace_id and ua.user_id = ca.user_id and ua.period_start = ca.period_start
	);

-- name: ListAgentUsageForWorkspace :many
select r.agent_id, coalesce(a.name, '')::text as agent_name, sum(cl.used_delta)::bigint as used
from credit_ledger cl
join credit_accounts ca on ca.id = cl.account_id
left join agent_runs r on r.id = cl.run_id
left join agents a on a.id = r.agent_id
where ca.workspace_id = $1 and ca.period_start = $2 and cl.used_delta <> 0
group by r.agent_id, a.name
order by used desc;
