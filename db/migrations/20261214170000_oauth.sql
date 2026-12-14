-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS oauth_clients (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  redirect_uris jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL DEFAULT 'pending' CHECK (status in ('pending', 'approved', 'rejected')),
  workspace_id uuid,
  created_by uuid,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY oauth_clients ADD CONSTRAINT fk_oauth_clients_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY oauth_clients ADD CONSTRAINT fk_oauth_clients_created_by FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS allowed_clients (
  workspace_id uuid NOT NULL,
  client_id uuid NOT NULL,
  max_scopes jsonb NOT NULL DEFAULT '["mcp:read"]'::jsonb,
  require_approval boolean NOT NULL DEFAULT true,
  PRIMARY KEY (workspace_id, client_id)
);

ALTER TABLE ONLY allowed_clients ADD CONSTRAINT fk_allowed_clients_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY allowed_clients ADD CONSTRAINT fk_allowed_clients_client FOREIGN KEY (client_id) REFERENCES oauth_clients(id) ON DELETE CASCADE;

-- one connection = one external agent principal
CREATE TABLE IF NOT EXISTS agent_connections (
  id uuid PRIMARY KEY,
  agent_id uuid NOT NULL UNIQUE,
  client_id uuid NOT NULL,
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  scopes jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL DEFAULT 'active' CHECK (status in ('active', 'revoked', 'suspended')),
  tool_call_count bigint NOT NULL DEFAULT 0,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_used_at timestamp with time zone,
  revoked_at timestamp with time zone
);
CREATE UNIQUE INDEX IF NOT EXISTS agent_connections_active_uniq
  ON agent_connections (client_id, user_id, workspace_id) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS agent_connections_user_idx ON agent_connections (user_id, workspace_id);

ALTER TABLE ONLY agent_connections ADD CONSTRAINT fk_agent_connections_agent FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_connections ADD CONSTRAINT fk_agent_connections_client FOREIGN KEY (client_id) REFERENCES oauth_clients(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_connections ADD CONSTRAINT fk_agent_connections_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_connections ADD CONSTRAINT fk_agent_connections_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS oauth_authorization_codes (
  code_hash text PRIMARY KEY,
  client_id uuid NOT NULL,
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  scopes jsonb NOT NULL,
  redirect_uri text NOT NULL,
  code_challenge text NOT NULL,
  resource text NOT NULL,
  expires_at timestamp with time zone NOT NULL,
  used boolean NOT NULL DEFAULT false
);

ALTER TABLE ONLY oauth_authorization_codes ADD CONSTRAINT fk_oauth_codes_client FOREIGN KEY (client_id) REFERENCES oauth_clients(id) ON DELETE CASCADE;
ALTER TABLE ONLY oauth_authorization_codes ADD CONSTRAINT fk_oauth_codes_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY oauth_authorization_codes ADD CONSTRAINT fk_oauth_codes_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS oauth_tokens (
  id uuid PRIMARY KEY,
  client_id uuid NOT NULL,
  connection_id uuid NOT NULL,
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind in ('access', 'refresh')),
  token_hash text NOT NULL UNIQUE,
  family_id uuid NOT NULL,
  scopes jsonb NOT NULL,
  expires_at timestamp with time zone NOT NULL,
  revoked_at timestamp with time zone,
  last_used_at timestamp with time zone
);
CREATE INDEX IF NOT EXISTS oauth_tokens_connection_idx ON oauth_tokens (connection_id);
CREATE INDEX IF NOT EXISTS oauth_tokens_family_idx ON oauth_tokens (family_id);

ALTER TABLE ONLY oauth_tokens ADD CONSTRAINT fk_oauth_tokens_client FOREIGN KEY (client_id) REFERENCES oauth_clients(id) ON DELETE CASCADE;
ALTER TABLE ONLY oauth_tokens ADD CONSTRAINT fk_oauth_tokens_connection FOREIGN KEY (connection_id) REFERENCES agent_connections(id) ON DELETE CASCADE;
ALTER TABLE ONLY oauth_tokens ADD CONSTRAINT fk_oauth_tokens_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY oauth_tokens ADD CONSTRAINT fk_oauth_tokens_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS consent_grants (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL,
  client_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  scopes jsonb NOT NULL,
  decision text NOT NULL CHECK (decision in ('approved', 'denied')),
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY consent_grants ADD CONSTRAINT fk_consent_grants_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY consent_grants ADD CONSTRAINT fk_consent_grants_client FOREIGN KEY (client_id) REFERENCES oauth_clients(id) ON DELETE CASCADE;
ALTER TABLE ONLY consent_grants ADD CONSTRAINT fk_consent_grants_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS consent_grants CASCADE;
DROP TABLE IF EXISTS oauth_tokens CASCADE;
DROP TABLE IF EXISTS oauth_authorization_codes CASCADE;
DROP TABLE IF EXISTS agent_connections CASCADE;
DROP TABLE IF EXISTS allowed_clients CASCADE;
DROP TABLE IF EXISTS oauth_clients CASCADE;
-- +goose StatementEnd
