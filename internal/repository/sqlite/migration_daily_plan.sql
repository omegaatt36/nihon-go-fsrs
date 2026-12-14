CREATE TABLE IF NOT EXISTS daily_plan_settings (
    user_id INTEGER PRIMARY KEY,
    new_limit INTEGER NOT NULL DEFAULT 5,
    minutes INTEGER NOT NULL DEFAULT 15,
    utc_offset_minutes INTEGER NOT NULL DEFAULT 480
);
CREATE TABLE IF NOT EXISTS daily_plan_introductions (
    user_id INTEGER NOT NULL,
    item_key TEXT NOT NULL,
    day TEXT NOT NULL,
    PRIMARY KEY (user_id, item_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_daily_plan_introductions_day ON daily_plan_introductions(user_id, day);
