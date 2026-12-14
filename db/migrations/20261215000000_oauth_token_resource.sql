-- +goose Up
-- +goose StatementBegin
ALTER TABLE oauth_tokens ADD COLUMN IF NOT EXISTS resource text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE oauth_tokens DROP COLUMN IF EXISTS resource;
-- +goose StatementEnd
