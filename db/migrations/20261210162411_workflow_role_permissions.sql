-- +goose Up
-- +goose StatementBegin
-- Workspaces created before the workflow object type existed never received
-- it on their default roles. Patch the seeded roles by name, keeping every
-- permission they already hold; custom roles are left for their owners.
update roles set permissions = permissions || jsonb_build_array(
	jsonb_build_object(
		'object_type', 'workflow',
		'object_id', '00000000-0000-0000-0000-000000000000',
		'user_id', '00000000-0000-0000-0000-000000000000',
		'level', case lower(name) when 'admin' then 62 else 2 end
	)
)
where lower(name) in ('admin', 'member', 'viewer')
	and not exists (
		select 1 from jsonb_array_elements(permissions) as permission
		where permission->>'object_type' = 'workflow'
	);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Data backfill only: workflow access can be revoked from the roles UI.
-- +goose StatementEnd
