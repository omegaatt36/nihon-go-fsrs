-- The daily new-item plan now covers every drill, so a reservation is keyed by
-- item kind as well. Reservations only gate today's count; progress rows already
-- mark earlier items as known, so the old vocabulary-only rows are not carried over.
DROP TABLE IF EXISTS daily_plan_introductions;
CREATE TABLE daily_plan_introductions (
    user_id INTEGER NOT NULL,
    item_kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    day TEXT NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_daily_plan_introductions_day ON daily_plan_introductions(user_id, day);
