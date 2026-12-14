-- direction). This file is the sqlc-visible twin of the
-- migrationAddProgressDirection string embedded into store.go's migrations
-- slice — see that Go doc comment for the full rationale. It exists as a
-- standalone .sql file (go:embed'd into the same Go string store.go executes
-- at runtime, rather than an inline Go string literal) purely so sqlc.yaml's
-- schema list can include it and type-check queries.sql against the
-- post-migration column set; schema.sql alone only describes the
-- pre-migration shape.
--
-- SQLite has no ALTER TABLE that changes a primary key, so this is the
-- standard rebuild dance: create the new-shape table, copy every existing
-- row across with direction set to '' (meaning "recorded before directions
-- were tracked" — never guessed, never dropped), drop the old table, and
-- rename the new one into its place.
CREATE TABLE progress_new (
    user_id    INTEGER NOT NULL,
    item_kind  TEXT    NOT NULL,
    item_key   TEXT    NOT NULL,
    direction  TEXT    NOT NULL DEFAULT '',
    box        INTEGER NOT NULL DEFAULT 0,
    due_at     TEXT    NOT NULL,
    correct    INTEGER NOT NULL DEFAULT 0,
    wrong      INTEGER NOT NULL DEFAULT 0,
    last_seen  TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key, direction)
) WITHOUT ROWID;

INSERT INTO progress_new (user_id, item_kind, item_key, direction, box, due_at, correct, wrong, last_seen)
SELECT user_id, item_kind, item_key, '', box, due_at, correct, wrong, last_seen
FROM progress;

DROP TABLE progress;

ALTER TABLE progress_new RENAME TO progress;

CREATE INDEX IF NOT EXISTS idx_progress_due
    ON progress(user_id, item_kind, due_at);
