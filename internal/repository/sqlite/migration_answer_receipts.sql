CREATE TABLE IF NOT EXISTS answer_receipts (
    user_id INTEGER NOT NULL,
    request_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    PRIMARY KEY (user_id, request_id)
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS idx_answer_history_card
    ON answer_history(user_id, item_kind, item_key, direction, id);
