-- migration_add_reminder_dedup adds the daily reminder dedup table. This
-- file is the sqlc-visible twin of the migrationAddReminderDedup string
-- embedded into store.go's migrations slice; it exists as a standalone .sql
-- file purely so sqlc.yaml's schema list can include it and type-check
-- queries.sql against the table. The key stores the local calendar date as
-- 'YYYY-MM-DD', one row per successful reminder send.
CREATE TABLE IF NOT EXISTS reminder_dedup (
    user_id INTEGER NOT NULL,
    day     TEXT    NOT NULL, -- 'YYYY-MM-DD' local calendar date
    PRIMARY KEY (user_id, day)
) WITHOUT ROWID;
