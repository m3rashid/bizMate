-- +goose Up
-- +goose StatementBegin

-- passkeys: one row per registered WebAuthn credential. The credential JSON
-- holds the public key, sign counter and flags the WebAuthn library needs.
CREATE TABLE IF NOT EXISTS user_passkeys (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL,
  credential_id bytea NOT NULL UNIQUE,
  credential text NOT NULL,
  name text NOT NULL DEFAULT '',
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_used_at timestamp with time zone
);

CREATE INDEX IF NOT EXISTS user_passkeys_user_id_idx ON user_passkeys (user_id);

ALTER TABLE ONLY user_passkeys ADD CONSTRAINT fk_user_passkeys_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- emailed one-time codes used as a fallback second factor at login
CREATE TABLE IF NOT EXISTS user_email_otps (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL,
  code_hash text NOT NULL,
  expires_at timestamp with time zone NOT NULL,
  used boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS user_email_otps_user_id_idx ON user_email_otps (user_id);

ALTER TABLE ONLY user_email_otps ADD CONSTRAINT fk_user_email_otps_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS user_email_otps;
DROP TABLE IF EXISTS user_passkeys;
-- +goose StatementEnd
