-- +goose Up
-- +goose StatementBegin
-- emails are case-insensitive (RFC 5321): fold existing rows and enforce
-- uniqueness on the folded form so registering BOB@x cannot squat bob@x
-- (which used to defeat invite acceptance and block the victim's OAuth login).
-- If the UPDATE fails, two accounts already differ only by case: resolve them
-- manually before re-running.
UPDATE users SET email = lower(email) WHERE email <> lower(email);

CREATE UNIQUE INDEX users_email_lower_unique ON users (lower(email));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX users_email_lower_unique;
-- +goose StatementEnd
