-- name: CreateCalendarEvent :exec
insert into calendar_event (
	workspace_id,
	id,
	name,
	description,
	start_time,
	end_time,
	is_private,
	recurrence_rule,
	created_by_id
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: AddCalendarEventParticipant :exec
insert into calendar_event_participants (user_id, event_id) values ($1, $2);

-- name: GetCalendarEventById :one
select * from calendar_event where id = $1 and workspace_id = $2 and deleted = false;

-- name: UpdateCalendarEvent :exec
update calendar_event
	set name = sqlc.arg(name),
		description = sqlc.arg(description),
		start_time = sqlc.arg(start_time)::TIMESTAMP WITH TIME ZONE,
		end_time = sqlc.arg(end_time)::TIMESTAMP WITH TIME ZONE,
		is_private = sqlc.arg(is_private),
		recurrence_rule = sqlc.arg(recurrence_rule)
	where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id) and deleted = false;

-- name: DeleteCalendarEvent :exec
update calendar_event set deleted = true where id = $1 and workspace_id = $2 and deleted = false;

-- name: GetCalendarEventsInRangeByWorkspace :many
SELECT ce.*
FROM calendar_event ce
LEFT JOIN calendar_event_participants cep
  ON cep.event_id = ce.id AND cep.user_id = $2 -- Current user ID
WHERE ce.deleted = false
  AND ce.workspace_id = $1
  AND (ce.is_private = false OR (sqlc.arg(is_private)::bool = true AND cep.event_id IS NOT NULL))
	AND (
		-- recurring masters are expanded in the handler: fetch them regardless of
		-- the window (their stored times are just the first occurrence)
		ce.recurrence_rule IS NOT NULL AND ce.recurrence_rule <> ''
		OR (
			ce.start_time >= sqlc.arg(start_time)::TIMESTAMP WITH TIME ZONE -- yyyy-mm-dd format
			AND ce.start_time <= sqlc.arg(end_time)::TIMESTAMP WITH TIME ZONE
			AND ce.end_time >= sqlc.arg(start_time)::TIMESTAMP WITH TIME ZONE
			AND ce.end_time <= sqlc.arg(end_time)::TIMESTAMP WITH TIME ZONE
		)
	);
