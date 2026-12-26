CREATE TABLE IF NOT EXISTS answer_history (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL,
    item_kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    direction TEXT NOT NULL,
    answered_at TEXT NOT NULL,
    previous_at TEXT,
    correct INTEGER NOT NULL,
    input_mode INTEGER NOT NULL,
    is_new INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_answer_history_user_time ON answer_history(user_id, answered_at);
