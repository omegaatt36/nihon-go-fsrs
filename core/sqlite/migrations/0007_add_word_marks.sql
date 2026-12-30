-- migration_add_word_marks adds the per-user word mark table. This file is
-- the sqlc-visible twin of the migrationAddWordMarks string embedded into
-- store.go's migrations slice; it exists as a standalone .sql file purely so
-- sqlc.yaml's schema list can include it. One row per (user, item_key);
-- mark distinguishes 'known' and 'weak'. vocab item keys are "Kanji\tKana",
-- so item_key must preserve tabs.
CREATE TABLE IF NOT EXISTS word_mark (
    user_id  INTEGER NOT NULL,
    item_key TEXT    NOT NULL, -- kana: hiragana glyph / vocab & verb: "Kanji\tKana"
    mark     TEXT    NOT NULL, -- 'known' | 'weak'
    PRIMARY KEY (user_id, item_key)
) WITHOUT ROWID;
