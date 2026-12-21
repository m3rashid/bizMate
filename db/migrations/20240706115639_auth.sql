-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS users (
  id uuid PRIMARY KEY,
  deleted boolean DEFAULT false,
  created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
  name VARCHAR(50) NOT NULL,
  email VARCHAR(50) NOT NULL UNIQUE,
  phone VARCHAR(15) NOT NULL,
  avatar text NOT NULL,
  deactivated boolean DEFAULT false,
  provider text NOT NULL CHECK(provider in ('google', 'credentials')),
  password text NOT NULL,
  refresh_token text NOT NULL,
  locale text NOT NULL DEFAULT 'en',
  token_version bigint NOT NULL DEFAULT 0,
  email_verified boolean NOT NULL DEFAULT false,
  two_factor_secret text,
  two_factor_enabled boolean NOT NULL DEFAULT false
);

-- emails are case-insensitive (RFC 5321): enforce uniqueness on the folded form so registering BOB@x cannot squat bob@x
CREATE UNIQUE INDEX users_email_lower_unique ON users (lower(email));

CREATE TABLE IF NOT EXISTS workspaces (
  id uuid PRIMARY KEY,
  name VARCHAR(50) NOT NULL,
	description VARCHAR(500),
  deleted boolean DEFAULT false,
	color VARCHAR(9) NOT NULL,
  created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
  created_by_id uuid NOT NULL
);

CREATE TABLE IF NOT EXISTS users_workspaces_relation (
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  deleted boolean DEFAULT false,
	PRIMARY KEY (user_id, workspace_id)
);

CREATE TABLE IF NOT EXISTS workspace_invites (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  email VARCHAR(50) NOT NULL,
  status int NOT NULL DEFAULT 0, -- 0=pending, 1=accepted, -1=rejected
	created_by_id uuid NOT NULL,
  created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY users_workspaces_relation ADD CONSTRAINT fk_users_workspace_relation_user FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE ONLY users_workspaces_relation ADD CONSTRAINT fk_users_workspace_relation_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id);

ALTER TABLE ONLY workspaces ADD CONSTRAINT fk_workspaces_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

-- revocable sessions: the JWT carries the session id and auth middleware rejects a token whose row is missing or revoked
CREATE TABLE IF NOT EXISTS user_sessions (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL,
  user_agent text NOT NULL DEFAULT '',
  ip text NOT NULL DEFAULT '',
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_seen_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  revoked boolean NOT NULL DEFAULT false
);

CREATE INDEX IF NOT EXISTS user_sessions_user_id_idx ON user_sessions (user_id);

ALTER TABLE ONLY user_sessions ADD CONSTRAINT fk_user_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- one-time 2FA recovery codes
CREATE TABLE IF NOT EXISTS user_recovery_codes (
  user_id uuid NOT NULL,
  code_hash text NOT NULL,
  used boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (user_id, code_hash)
);

ALTER TABLE ONLY user_recovery_codes ADD CONSTRAINT fk_user_recovery_codes_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- passkeys: one row per registered WebAuthn credential; the credential JSON holds the public key, sign counter and flags the WebAuthn library needs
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

-- 50 characters is shorter than many real addresses (and the e2e fixtures): invites and signups failed with SQLSTATE 22001; text keeps the unique lower(email) index working
ALTER TABLE users ALTER COLUMN email TYPE text;
ALTER TABLE workspace_invites ALTER COLUMN email TYPE text;

-- workspace_invites referenced nothing: orphans survived workspace deletion
ALTER TABLE workspace_invites
	ADD CONSTRAINT fk_workspace_invites_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE NOT VALID,
	ADD CONSTRAINT fk_workspace_invites_created_by FOREIGN KEY (created_by_id) REFERENCES users(id) ON DELETE CASCADE NOT VALID;
CREATE INDEX IF NOT EXISTS idx_workspace_invites_workspace ON workspace_invites (workspace_id, created_at DESC);

-- Activity log: append-only, filtered by workspace/user/time (formerly the MongoDB "logs" collection).
CREATE TABLE IF NOT EXISTS activity_logs (
  id uuid PRIMARY KEY,
  time timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  user_email text NOT NULL DEFAULT '',
  log_level smallint NOT NULL DEFAULT 0,
  workspace_id uuid NOT NULL,
  object_type text NOT NULL DEFAULT '',
  code text NOT NULL DEFAULT '',
  data jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS activity_logs_workspace_time ON activity_logs (workspace_id, time DESC);
CREATE INDEX IF NOT EXISTS activity_logs_workspace_user_time ON activity_logs (workspace_id, user_email, time DESC);
CREATE INDEX IF NOT EXISTS activity_logs_user_time ON activity_logs (user_email, time DESC);
-- per-agent filtering of the activity feed reads the payload, not a column
CREATE INDEX IF NOT EXISTS activity_logs_agent_time ON activity_logs ((data->>'agent_id'), time DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS activity_logs CASCADE;
DROP INDEX IF EXISTS idx_workspace_invites_workspace;
ALTER TABLE workspace_invites DROP CONSTRAINT IF EXISTS fk_workspace_invites_created_by;
ALTER TABLE workspace_invites DROP CONSTRAINT IF EXISTS fk_workspace_invites_workspace;
-- narrowing back fails if any stored address is longer than 50 characters
ALTER TABLE workspace_invites ALTER COLUMN email TYPE varchar(50);
ALTER TABLE users ALTER COLUMN email TYPE varchar(50);
DROP TABLE IF EXISTS user_email_otps;
DROP TABLE IF EXISTS user_passkeys;
DROP TABLE IF EXISTS user_recovery_codes CASCADE;
DROP TABLE IF EXISTS user_sessions CASCADE;
DROP INDEX IF EXISTS users_email_lower_unique;
DROP TABLE IF EXISTS workspace_invites CASCADE;
DROP TABLE IF EXISTS users_workspaces_relation CASCADE;
DROP TABLE IF EXISTS workspaces CASCADE;
DROP TABLE IF EXISTS users CASCADE;
-- +goose StatementEnd
