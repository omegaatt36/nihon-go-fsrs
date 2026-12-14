-- migration_add_daily_activity adds the daily activity table. This file is
-- the sqlc-visible twin of the migrationAddDailyActivity string embedded into
-- store.go's migrations slice; it exists as a standalone .sql file purely so
-- sqlc.yaml's schema list can include it and type-check queries.sql against
-- the table. The key stores the learner's local calendar date as
-- 'YYYY-MM-DD', one row per (user, activity day); same-day re-answers rely
-- on the primary key so they can never produce duplicate rows.
CREATE TABLE IF NOT EXISTS daily_activity (
    user_id INTEGER NOT NULL,
    day     TEXT    NOT NULL, -- 'YYYY-MM-DD' learner-local calendar date
    PRIMARY KEY (user_id, day)
) WITHOUT ROWID;
