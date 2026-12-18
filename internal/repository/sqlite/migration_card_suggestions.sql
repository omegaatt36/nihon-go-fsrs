-- Sentence cards an AI assistant suggested, waiting for the learner to add
-- or dismiss them in the app.
CREATE TABLE IF NOT EXISTS card_suggestions (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    source     TEXT    NOT NULL, -- the assistant's name
    said       TEXT    NOT NULL,
    ja         TEXT    NOT NULL,
    zh         TEXT    NOT NULL,
    note       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, ja)
);
