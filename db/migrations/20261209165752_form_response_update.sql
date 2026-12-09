-- +goose Up
-- +goose StatementBegin
ALTER TABLE forms ADD COLUMN allow_response_update boolean NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE forms DROP COLUMN allow_response_update;
-- +goose StatementEnd
