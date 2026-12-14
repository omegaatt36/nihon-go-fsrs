-- Rows written before per-direction tracking was introduced have an empty
-- direction. Resolve those rows to the drill's historical default so an
-- answer updates the row that the mixed due queue displayed.
--
-- Rebuild the table instead of updating in place: a broken deployment may
-- already have both the legacy row and a new default-direction row for the
-- same item. Grouping them prevents a primary-key collision and preserves
-- the accumulated counters while keeping the weakest box and earliest due
-- time.
CREATE TABLE progress_repaired (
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

INSERT INTO progress_repaired (user_id, item_kind, item_key, direction, box, due_at, correct, wrong, last_seen)
SELECT user_id,
       item_kind,
       item_key,
       CASE
           WHEN direction <> '' THEN direction
           WHEN item_kind = 'kana' THEN 'forward'
           WHEN item_kind = 'vocab' THEN 'kanji_to_reading'
           WHEN item_kind = 'verb' THEN 'masu'
           ELSE direction
       END AS resolved_direction,
       MIN(box),
       MIN(due_at),
       SUM(correct),
       SUM(wrong),
       MAX(last_seen)
FROM progress
GROUP BY user_id,
         item_kind,
         item_key,
         CASE
             WHEN direction <> '' THEN direction
             WHEN item_kind = 'kana' THEN 'forward'
             WHEN item_kind = 'vocab' THEN 'kanji_to_reading'
             WHEN item_kind = 'verb' THEN 'masu'
             ELSE direction
         END;

DROP TABLE progress;

ALTER TABLE progress_repaired RENAME TO progress;

CREATE INDEX IF NOT EXISTS idx_progress_due
    ON progress(user_id, item_kind, due_at);
