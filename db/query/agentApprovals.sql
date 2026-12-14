-- name: CreateAgentAction :one
insert into agent_actions (
  id, run_id, object_type, object_id, operation, input, diff, risk, status, approval_id, undo_payload, undo_expires_at
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
returning *;

-- name: GetAgentAction :one
select * from agent_actions where id = $1;

-- name: ClaimAgentAction :one
update agent_actions set status = 'executing'
where id = $1 and status = 'approved'
returning *;

-- name: SetAgentActionStatus :one
update agent_actions set status = $2, executed_at = $3
where id = $1 and status = $4
returning *;

-- name: CreateApprovalRequest :one
insert into approval_requests (id, action_id, owner_id)
values ($1, $2, $3)
returning *;

-- name: GetApprovalRequest :one
select * from approval_requests where id = $1;

-- name: DecideApprovalRequest :one
update approval_requests
set status = $2, approver_id = $3, decision_note = $4, decided_at = now()
where id = $1 and status = 'pending'
returning *;

-- name: ListPendingApprovalsForOwner :many
select * from approval_requests
where owner_id = $1 and status = 'pending'
order by created_at desc;

-- name: CancelApprovalsForRun :exec
update approval_requests set status = 'canceled', decided_at = now()
where status = 'pending'
  and action_id in (select id from agent_actions where run_id = $1);
