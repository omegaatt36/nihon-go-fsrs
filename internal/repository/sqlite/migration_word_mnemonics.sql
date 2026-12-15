CREATE TABLE IF NOT EXISTS word_mnemonics (
    user_id    INTEGER NOT NULL,
    item_key   TEXT    NOT NULL,
    locale     TEXT    NOT NULL,
    body       TEXT    NOT NULL, -- JSON: tip and examples
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_key, locale)
) WITHOUT ROWID;
