CREATE TABLE IF NOT EXISTS progress (
    user_id    INTEGER NOT NULL,
    item_kind  TEXT    NOT NULL, -- 'kana' | 'vocab'
    item_key   TEXT    NOT NULL, -- kana: hiragana glyph / vocab: "Kanji\tKana"
    box        INTEGER NOT NULL DEFAULT 0,
    due_at     TEXT    NOT NULL, -- RFC3339 UTC
    correct    INTEGER NOT NULL DEFAULT 0,
    wrong      INTEGER NOT NULL DEFAULT 0,
    last_seen  TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key)
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS idx_progress_due
    ON progress(user_id, item_kind, due_at);
