-- +goose Up
-- +goose StatementBegin
-- 50 characters is shorter than many real addresses (and the e2e fixtures):
-- invites and signups failed with SQLSTATE 22001. text keeps the unique
-- lower(email) index working.
ALTER TABLE users ALTER COLUMN email TYPE text;
ALTER TABLE workspace_invites ALTER COLUMN email TYPE text;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- narrowing back fails if any stored address is longer than 50 characters
ALTER TABLE users ALTER COLUMN email TYPE varchar(50);
ALTER TABLE workspace_invites ALTER COLUMN email TYPE varchar(50);
-- +goose StatementEnd
