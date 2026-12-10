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

-- emails are case-insensitive (RFC 5321): enforce uniqueness on the folded
-- form so registering BOB@x cannot squat bob@x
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

-- revocable sessions: the JWT carries the session id and auth middleware
-- rejects a token whose row is missing or revoked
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS user_recovery_codes CASCADE;
DROP TABLE IF EXISTS user_sessions CASCADE;
DROP INDEX IF EXISTS users_email_lower_unique;
DROP TABLE IF EXISTS workspace_invites CASCADE;
DROP TABLE IF EXISTS users_workspaces_relation CASCADE;
DROP TABLE IF EXISTS workspaces CASCADE;
DROP TABLE IF EXISTS users CASCADE;
-- +goose StatementEnd
