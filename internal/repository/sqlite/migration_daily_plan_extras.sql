-- New items a learner asked for beyond their daily limit, for one day only. The
-- saved limit in daily_plan_settings does not change.
CREATE TABLE IF NOT EXISTS daily_plan_extras (
    user_id INTEGER PRIMARY KEY,
    day     TEXT    NOT NULL, -- the learner's local date the extra items belong to
    extra   INTEGER NOT NULL
);
