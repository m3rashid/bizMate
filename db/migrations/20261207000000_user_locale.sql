-- +goose Up
-- +goose StatementBegin
ALTER TABLE users ADD COLUMN locale text NOT NULL DEFAULT 'en';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE users DROP COLUMN locale;
-- +goose StatementEnd
