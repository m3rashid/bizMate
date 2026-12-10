-- +goose Up
-- +goose StatementBegin
ALTER TABLE calendar_event ADD COLUMN reminder_minutes integer NOT NULL DEFAULT 0;

-- one row per event occurrence and recipient, so a reminder is sent once
CREATE TABLE IF NOT EXISTS calendar_event_reminder_log (
	event_id uuid NOT NULL,
	occurrence_time timestamp with time zone NOT NULL,
	user_id uuid NOT NULL,
	sent_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (event_id, occurrence_time, user_id)
);

ALTER TABLE ONLY calendar_event_reminder_log ADD CONSTRAINT fk_calendar_event_reminder_log_event FOREIGN KEY (event_id) REFERENCES calendar_event(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY calendar_event_reminder_log ADD CONSTRAINT fk_calendar_event_reminder_log_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

-- the reminder worker scans upcoming events by start time
CREATE INDEX IF NOT EXISTS idx_calendar_event_start ON calendar_event (start_time) WHERE deleted = false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS calendar_event_reminder_log;
DROP INDEX IF EXISTS idx_calendar_event_start;
ALTER TABLE calendar_event DROP COLUMN reminder_minutes;
-- +goose StatementEnd
