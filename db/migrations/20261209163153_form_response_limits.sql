-- +goose Up
-- +goose StatementBegin
ALTER TABLE forms ADD COLUMN max_responses integer NOT NULL DEFAULT 0;
ALTER TABLE forms ADD COLUMN closes_at timestamp with time zone;
ALTER TABLE forms ADD COLUMN one_response_per_email boolean NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE forms DROP COLUMN max_responses;
ALTER TABLE forms DROP COLUMN closes_at;
ALTER TABLE forms DROP COLUMN one_response_per_email;
-- +goose StatementEnd
