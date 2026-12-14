-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS notifications (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  user_id uuid NOT NULL,
  category VARCHAR(50) NOT NULL,
  title TEXT NOT NULL,
  body TEXT NOT NULL DEFAULT '',
  link TEXT NOT NULL DEFAULT '',
  entity_id uuid,
  subject_id TEXT,
  in_app boolean NOT NULL DEFAULT true,
  read_at timestamp with time zone,
  emailed_at timestamp with time zone,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY notifications ADD CONSTRAINT fk_notifications_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY notifications ADD CONSTRAINT fk_notifications_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_notifications_user_workspace_created ON notifications (user_id, workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_user_entity_created ON notifications (user_id, entity_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_pending_email ON notifications (user_id, workspace_id) WHERE emailed_at IS NULL;

CREATE TABLE IF NOT EXISTS notification_preferences (
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  category VARCHAR(50) NOT NULL,
  in_app boolean NOT NULL DEFAULT true,
  email boolean NOT NULL DEFAULT true,
  PRIMARY KEY (user_id, workspace_id, category)
);

ALTER TABLE ONLY notification_preferences ADD CONSTRAINT fk_notification_preferences_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY notification_preferences ADD CONSTRAINT fk_notification_preferences_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;

-- transactional email queue: handlers enqueue, the outbox worker sends
CREATE TABLE IF NOT EXISTS email_outbox (
  id uuid PRIMARY KEY,
  to_address TEXT NOT NULL,
  subject TEXT NOT NULL,
  body_text TEXT NOT NULL DEFAULT '',
  body_html TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending',
  attempts int NOT NULL DEFAULT 0,
  next_attempt_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_error TEXT,
  sent_at timestamp with time zone,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_email_outbox_due ON email_outbox (next_attempt_at) WHERE status = 'pending';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS email_outbox;
DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS notifications;
-- +goose StatementEnd
