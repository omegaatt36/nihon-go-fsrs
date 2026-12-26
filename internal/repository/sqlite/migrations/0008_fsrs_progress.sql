-- migration_fsrs_progress replaces the Leitner progress table with an FSRS one.
-- Existing progress is discarded: a Leitner box carries no stability or
-- difficulty to seed from, so every item restarts as new. word_mark and the
-- activity tables are untouched. This file is the sqlc-visible twin of the
-- migrationFSRSProgress string embedded into store.go's migrations slice.
DROP TABLE progress;

CREATE TABLE progress (
    user_id         INTEGER NOT NULL,
    item_kind       TEXT    NOT NULL, -- 'kana' | 'vocab' | 'verb' | 'particle' | 'cloze'
    item_key        TEXT    NOT NULL, -- kana: hiragana glyph / vocab & verb: "Kanji\tKana"
    direction       TEXT    NOT NULL DEFAULT '',
    state           INTEGER NOT NULL DEFAULT 0, -- fsrs.State: 0 new, 1 learning, 2 review, 3 relearning
    stability       REAL    NOT NULL DEFAULT 0, -- days for recall to decay to 90%
    difficulty      REAL    NOT NULL DEFAULT 0,
    remaining_steps INTEGER NOT NULL DEFAULT 0,
    due_at          TEXT    NOT NULL, -- RFC3339 UTC
    correct         INTEGER NOT NULL DEFAULT 0,
    wrong           INTEGER NOT NULL DEFAULT 0,
    last_seen       TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key, direction)
) WITHOUT ROWID;

CREATE INDEX idx_progress_due
    ON progress(user_id, item_kind, due_at);
