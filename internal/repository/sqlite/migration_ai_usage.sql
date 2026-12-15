CREATE TABLE IF NOT EXISTS ai_usage (
    user_id INTEGER NOT NULL,
    feature TEXT    NOT NULL,
    day     TEXT    NOT NULL, -- YYYY-MM-DD in the learner's zone
    count   INTEGER NOT NULL,
    PRIMARY KEY (user_id, feature, day)
) WITHOUT ROWID;
