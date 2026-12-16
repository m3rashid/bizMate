-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS calendar_event (
	id uuid PRIMARY KEY,
	deleted boolean DEFAULT false,
	created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	name VARCHAR(100) NOT NULL,
	is_private boolean DEFAULT false,
	start_time TIMESTAMP WITH TIME ZONE NOT NULL,
	end_time TIMESTAMP WITH TIME ZONE NOT NULL,
	recurrence_rule VARCHAR(500), -- iCal RFC 5545
	description text,
	created_by_id uuid NOT NULL,
	workspace_id uuid NOT NULL,
	location VARCHAR(255),
	is_all_day boolean NOT NULL DEFAULT false,
	color VARCHAR(20),
	reminder_minutes integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS calendar_event_exceptions (
	id uuid PRIMARY KEY,
	event_id uuid NOT NULL,
	occurrence_time TIMESTAMP WITH TIME ZONE NOT NULL,
	action int NOT NULL DEFAULT 0, -- 0=skip, 1=modify, 2=cancel
	created_by_id uuid NOT NULL
);

CREATE TABLE IF NOT EXISTS calendar_event_participants (
	user_id uuid NOT NULL,
	event_id uuid NOT NULL,
	PRIMARY KEY (user_id, event_id)
);

CREATE TABLE IF NOT EXISTS calendar_event_invites (
	id uuid PRIMARY KEY,
	event_id uuid NOT NULL,
	user_id uuid NOT NULL,
	status int NOT NULL DEFAULT 0, -- 0=pending, 1=accepted, -1=rejected
	created_by_id uuid NOT NULL,
	created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- one row per event occurrence and recipient, so a reminder is sent once
CREATE TABLE IF NOT EXISTS calendar_event_reminder_log (
	event_id uuid NOT NULL,
	occurrence_time timestamp with time zone NOT NULL,
	user_id uuid NOT NULL,
	sent_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (event_id, occurrence_time, user_id)
);

ALTER TABLE ONLY calendar_event ADD CONSTRAINT fk_calendar_event_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY calendar_event ADD CONSTRAINT fk_calendar_event_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;

ALTER TABLE ONLY calendar_event_exceptions ADD CONSTRAINT fk_calendar_event_exception_event FOREIGN KEY (event_id) REFERENCES calendar_event(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY calendar_event_exceptions ADD CONSTRAINT fk_calendar_event_exception_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

ALTER TABLE ONLY calendar_event_participants ADD CONSTRAINT fk_calendar_event_participants_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY calendar_event_participants ADD CONSTRAINT fk_calendar_event_participants_event FOREIGN KEY (event_id) REFERENCES calendar_event(id) ON UPDATE CASCADE ON DELETE CASCADE;

ALTER TABLE ONLY calendar_event_invites ADD CONSTRAINT fk_calendar_event_invite_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY calendar_event_invites ADD CONSTRAINT fk_calendar_event_invite_event FOREIGN KEY (event_id) REFERENCES calendar_event(id) ON UPDATE CASCADE ON DELETE CASCADE;

ALTER TABLE ONLY calendar_event_reminder_log ADD CONSTRAINT fk_calendar_event_reminder_log_event FOREIGN KEY (event_id) REFERENCES calendar_event(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY calendar_event_reminder_log ADD CONSTRAINT fk_calendar_event_reminder_log_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

-- the reminder worker scans upcoming events by start time
CREATE INDEX IF NOT EXISTS idx_calendar_event_start ON calendar_event (start_time) WHERE deleted = false;

-- range queries filter by workspace, children are looked up by event
CREATE INDEX IF NOT EXISTS idx_calendar_event_workspace ON calendar_event (workspace_id, start_time) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_calendar_event_participants_event ON calendar_event_participants (event_id);
CREATE INDEX IF NOT EXISTS idx_calendar_event_exceptions_event ON calendar_event_exceptions (event_id);
-- two concurrent saves could insert the same invite twice
DELETE FROM calendar_event_invites a USING calendar_event_invites b
	WHERE a.ctid < b.ctid AND a.event_id = b.event_id AND a.user_id = b.user_id;
CREATE UNIQUE INDEX IF NOT EXISTS uq_calendar_event_invites_event_user ON calendar_event_invites (event_id, user_id);
CREATE INDEX IF NOT EXISTS idx_calendar_event_invites_event ON calendar_event_invites (event_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_calendar_event_invites_event;
DROP INDEX IF EXISTS uq_calendar_event_invites_event_user;
DROP INDEX IF EXISTS idx_calendar_event_exceptions_event;
DROP INDEX IF EXISTS idx_calendar_event_participants_event;
DROP INDEX IF EXISTS idx_calendar_event_workspace;
DROP TABLE IF EXISTS calendar_event_reminder_log CASCADE;
DROP INDEX IF EXISTS idx_calendar_event_start;
DROP TABLE IF EXISTS calendar_event_invites CASCADE;
DROP TABLE IF EXISTS calendar_event_participants CASCADE;
DROP TABLE IF EXISTS calendar_event_exceptions CASCADE;
DROP TABLE IF EXISTS calendar_event CASCADE;
-- +goose StatementEnd
