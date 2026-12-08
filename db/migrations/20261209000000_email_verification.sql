-- +goose Up
-- +goose StatementBegin
-- Existing accounts are grandfathered as verified: only new password signups
-- must prove ownership of their address before they can log in or hold invites.
-- Google signups are verified by Google and keep the default.
ALTER TABLE users ADD COLUMN email_verified boolean NOT NULL DEFAULT true;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE users DROP COLUMN email_verified;
-- +goose StatementEnd
