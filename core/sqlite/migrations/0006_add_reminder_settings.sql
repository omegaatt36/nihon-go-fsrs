-- migration_add_reminder_settings adds the per-user reminder settings table.
-- This file is the sqlc-visible twin of the migrationAddReminderSettings
-- string embedded into store.go's migrations slice; it exists as a standalone
-- .sql file purely so sqlc.yaml's schema list can include it and type-check
-- queries.sql against the table. A missing row means reminder-disabled, so
-- the columns carry defaults matching the spec (05:30 at UTC+8).
CREATE TABLE IF NOT EXISTS reminder_settings (
    user_id            INTEGER PRIMARY KEY,
    enabled            INTEGER NOT NULL DEFAULT 0, -- 0/1 boolean
    minute_of_day      INTEGER NOT NULL DEFAULT 330, -- 05:30
    utc_offset_minutes INTEGER NOT NULL DEFAULT 480  -- UTC+8
);
