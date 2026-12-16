CREATE TABLE IF NOT EXISTS corrections (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    said       TEXT    NOT NULL, -- what the learner said
    ja         TEXT    NOT NULL, -- the more natural version, the sentence card's key
    zh         TEXT    NOT NULL, -- its meaning in the learner's language
    note       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, ja)
);
