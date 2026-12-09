-- +goose Up
-- +goose StatementBegin
-- Existing roles were seeded before tasks and projects existed. Mirror a
-- role's form access onto the new object types so access keeps following
-- roles: a Viewer keeps read-only, a Member read-only, an Admin the same
-- create/update/delete/export set. Roles that already carry the type are left
-- untouched, and a role with no form access gains nothing.
UPDATE roles r
SET permissions = r.permissions || sub.missing
FROM (
	SELECT r2.id, jsonb_agg(jsonb_build_object(
		'object_type', t.new_type,
		'object_id', '00000000-0000-0000-0000-000000000000',
		'user_id', '00000000-0000-0000-0000-000000000000',
		'level', lvl.level
	)) AS missing
	FROM roles r2
	CROSS JOIN (VALUES ('task'), ('project')) AS t(new_type)
	JOIN LATERAL (
		SELECT max((p->>'level')::int) AS level
		FROM jsonb_array_elements(r2.permissions) p
		WHERE p->>'object_type' = 'form'
			AND coalesce(p->>'object_id', '00000000-0000-0000-0000-000000000000') = '00000000-0000-0000-0000-000000000000'
	) lvl ON lvl.level IS NOT NULL
	WHERE NOT EXISTS (
		SELECT 1 FROM jsonb_array_elements(r2.permissions) q WHERE q->>'object_type' = t.new_type
	)
	GROUP BY r2.id
) sub
WHERE r.id = sub.id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Data backfill only: removing permissions again could revoke grants people
-- made on purpose after this ran, so the down migration is a no-op.
SELECT 1;
-- +goose StatementEnd
