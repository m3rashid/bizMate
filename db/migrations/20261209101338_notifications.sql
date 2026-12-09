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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS notifications;
-- +goose StatementEnd
