-- name: CreateAgentAction :one
insert into agent_actions (
  id, run_id, object_type, object_id, operation, input, diff, risk, status, approval_id, undo_payload, undo_expires_at, tool_name
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
returning *;

-- name: GetAgentAction :one
select * from agent_actions where id = $1;

-- name: GetAgentActionForUpdate :one
select * from agent_actions where id = $1 for update;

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

-- name: GetApprovalRequestForUpdate :one
select * from approval_requests where id = $1 for update;

-- name: DecideApprovalRequest :one
update approval_requests
set status = $2, approver_id = $3, decision_note = $4, decided_at = now()
where id = $1 and status = 'pending'
returning *;

-- name: ListPendingApprovalsForOwner :many
select * from approval_requests
where owner_id = $1 and status = 'pending'
order by created_at desc;

-- name: ListPendingApprovalsForWorkspace :many
select ar.* from approval_requests ar
join agent_actions aa on aa.id = ar.action_id
join agent_runs r on r.id = aa.run_id
where ar.owner_id = $1 and ar.status = 'pending' and r.workspace_id = $2
order by ar.created_at desc;

-- name: ListPendingApprovalCards :many
select ar.id as approval_id, ar.owner_id, ar.created_at,
       aa.id as action_id, aa.tool_name, aa.risk, aa.object_type, aa.object_id,
       r.id as run_id, r.prompt, r.status as run_status,
       ag.id as agent_id, ag.name as agent_name
from approval_requests ar
join agent_actions aa on aa.id = ar.action_id
join agent_runs r on r.id = aa.run_id
join agents ag on ag.id = r.agent_id
where ar.status = 'pending' and r.workspace_id = $1
  and (sqlc.narg('owner_id')::uuid is null or ar.owner_id = sqlc.narg('owner_id')::uuid)
order by ar.created_at desc;

-- name: CancelApprovalsForRun :exec
with canceled as (
  update approval_requests set status = 'canceled', decided_at = now()
  where status = 'pending'
    and action_id in (select aa.id from agent_actions aa where aa.run_id = $1)
  returning action_id
)
update agent_actions set status = 'failed'
where id in (select action_id from canceled) and status in ('pending_approval', 'approved');

-- name: ExpireStaleApprovals :many
update approval_requests
set status = 'expired', decided_at = now()
where status = 'pending' and created_at < $1
returning *;

-- name: UpdateAgentActionProposal :one
update agent_actions set input = $2, diff = $3
where id = $1 and status = 'pending_approval'
returning *;

-- name: SetAgentActionUndoPayload :exec
update agent_actions set undo_payload = $2, undo_expires_at = $3 where id = $1;

-- name: ListUndoableActionsForRun :many
select * from agent_actions
where run_id = $1 and status = 'done' and undo_payload is not null
  and (undo_expires_at is null or undo_expires_at > now())
order by created_at;

-- name: FindPendingActionByInput :one
select aa.* from agent_actions aa
join agent_runs r on r.id = aa.run_id
where r.agent_id = $1
  and aa.tool_name = $2
  and aa.input = $3
  and aa.status = 'pending_approval'
order by aa.created_at desc
limit 1;
