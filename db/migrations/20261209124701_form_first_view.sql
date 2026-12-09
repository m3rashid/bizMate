-- +goose Up
-- +goose StatementBegin
ALTER TABLE forms ADD COLUMN IF NOT EXISTS first_viewed_at timestamp with time zone;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE forms DROP COLUMN IF EXISTS first_viewed_at;
-- +goose StatementEnd
