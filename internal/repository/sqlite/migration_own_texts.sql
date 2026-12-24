-- Texts only their learner reads: pasted ones, and ones the AI wrote for them.
CREATE TABLE IF NOT EXISTS own_texts (
    id         INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused, as devices keep reading progress under it
    user_id    INTEGER NOT NULL,
    title      TEXT    NOT NULL,
    sentences  TEXT    NOT NULL, -- one per line
    meanings   TEXT    NOT NULL, -- one translation per line; empty without translations
    by_ai      INTEGER NOT NULL, -- 0/1 boolean
    created_at TEXT    NOT NULL  -- RFC3339 UTC
);
CREATE INDEX IF NOT EXISTS own_texts_user ON own_texts(user_id);
