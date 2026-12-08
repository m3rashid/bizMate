-- +goose Up
-- +goose StatementBegin
ALTER TABLE roles
	ADD CONSTRAINT uq_roles_id_workspace UNIQUE (id, workspace_id);

ALTER TABLE roles_users_relation
	ADD CONSTRAINT fk_roles_users_role_workspace
	FOREIGN KEY (role_id, workspace_id) REFERENCES roles(id, workspace_id);

ALTER TABLE roles_users_relation
	ADD CONSTRAINT fk_roles_users_user_workspace
	FOREIGN KEY (user_id, workspace_id) REFERENCES users_workspaces_relation(user_id, workspace_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE roles_users_relation DROP CONSTRAINT fk_roles_users_user_workspace;
ALTER TABLE roles_users_relation DROP CONSTRAINT fk_roles_users_role_workspace;
ALTER TABLE roles DROP CONSTRAINT uq_roles_id_workspace;
-- +goose StatementEnd
