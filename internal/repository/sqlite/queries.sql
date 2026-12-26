-- name: GetProgress :one
SELECT user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen
FROM progress
WHERE user_id = ? AND item_kind = ? AND item_key = ? AND direction = ?;

-- name: UpsertProgress :exec
INSERT INTO progress (user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (user_id, item_kind, item_key, direction) DO UPDATE SET
    state = excluded.state,
    stability = excluded.stability,
    difficulty = excluded.difficulty,
    remaining_steps = excluded.remaining_steps,
    due_at = excluded.due_at,
    correct = excluded.correct,
    wrong = excluded.wrong,
    last_seen = excluded.last_seen;

-- name: DueItems :many
SELECT user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen
FROM progress
WHERE user_id = ? AND item_kind = ? AND direction = ? AND due_at <= ?
ORDER BY due_at ASC
LIMIT ?;

-- name: DueItemsAcrossKinds :many
-- Same shape and ordering as DueItems, but with the item_kind/direction
-- filters dropped entirely so the mixed review queue can pull the single
-- most-overdue item across every drill and direction, not just one. Query
-- comments in this file stay ASCII-only: sqlc's sqlite source-extraction
-- has a byte-offset bug that corrupts the generated file when a comment
-- ahead of a query contains multi-byte characters.
SELECT user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen
FROM progress
WHERE user_id = ? AND due_at <= ?
ORDER BY due_at ASC
LIMIT ?;

-- name: ProgressTouchedSince :many
-- Every progress row last answered at or after the cutoff, across all kinds
-- and directions, newest first. Backs the daily digest.
SELECT user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen
FROM progress
WHERE user_id = ? AND last_seen >= ?
ORDER BY last_seen DESC;

-- name: SeenItemKeys :many
SELECT item_key
FROM progress
WHERE user_id = ? AND item_kind = ? AND direction = ?;

-- name: KindProgressRows :many
-- Every progress row of one kind, for the aggregates that need a per-row
-- retrievability: SQLite has no forgetting curve, so Go computes it.
SELECT user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen
FROM progress
WHERE user_id = ? AND item_kind = ?;

-- name: LearnedItemKeys :many
-- Items whose every direction is in the review state (2). One direction still
-- being learned or relearned keeps the whole item out.
SELECT item_key
FROM progress
WHERE user_id = ? AND item_kind = ?
GROUP BY item_key
HAVING MIN(state) = 2 AND MAX(state) = 2;

-- name: LearnedItemKeysIn :many
-- Items in the review state (2) in one direction, whatever their others are in.
SELECT item_key
FROM progress
WHERE user_id = ? AND item_kind = ? AND direction = ? AND state = 2;

-- name: ItemProgressRows :many
-- Every direction's progress row for one item, for the browse detail page's
-- per-direction progress table.
SELECT user_id, item_kind, item_key, direction, state, stability, difficulty, remaining_steps, due_at, correct, wrong, last_seen
FROM progress
WHERE user_id = ? AND item_kind = ? AND item_key = ?
ORDER BY direction ASC;

-- name: Totals :one
SELECT COALESCE(SUM(correct), 0) AS total_correct, COALESCE(SUM(wrong), 0) AS total_wrong
FROM progress
WHERE user_id = ? AND item_kind = ?;

-- name: RecentlySeenCount :one
SELECT COUNT(*) AS n
FROM progress
WHERE user_id = ? AND item_kind = ? AND last_seen >= ?;

-- name: MostMissed :many
SELECT p.item_key,
       MIN(p.due_at) AS due_at,
       COALESCE(SUM(p.correct), 0) AS correct,
       COALESCE(SUM(p.wrong), 0) AS wrong,
       MAX(p.last_seen) AS last_seen,
       -- worst_direction: the single direction with the most wrong answers
       -- for this item, ties broken alphabetically for determinism. The
       -- other columns aggregate across every direction (an item is only as
       -- learned as its weakest direction), but a retry link can only jump
       -- to one direction, so this picks the one the learner most needs.
       (
           SELECT p2.direction FROM progress p2
           WHERE p2.user_id = p.user_id AND p2.item_kind = p.item_kind AND p2.item_key = p.item_key
           ORDER BY p2.wrong DESC, p2.direction ASC
           LIMIT 1
       ) AS worst_direction
FROM progress p
WHERE p.user_id = ? AND p.item_kind = ?
GROUP BY p.item_key
HAVING SUM(p.wrong) > 0
ORDER BY SUM(p.wrong) DESC, MAX(p.last_seen) DESC
LIMIT ?;

-- DeleteGuestProgressBefore expires guest progress: purges progress rows
-- whose user_id is in the guest namespace (negative) and whose last_seen is
-- strictly older than the supplied cutoff. The negative-userID gate is
-- structural (the query has no userID argument), so Telegram rows (positive
-- user_id) and the 0 sentinel are never touched.
-- name: DeleteGuestProgressBefore :exec
DELETE FROM progress
WHERE user_id < 0 AND last_seen < ?;

-- name: UpsertWordMark :exec
INSERT INTO word_mark (user_id, item_key, mark)
VALUES (?, ?, ?)
ON CONFLICT (user_id, item_key) DO UPDATE SET
    mark = excluded.mark;

-- name: DeleteWordMark :exec
DELETE FROM word_mark
WHERE user_id = ? AND item_key = ?;

-- name: WordMarksForUser :many
SELECT item_key, mark
FROM word_mark
WHERE user_id = ?;

-- name: KnownUsers :many
SELECT DISTINCT user_id
FROM progress
WHERE user_id > 0
ORDER BY user_id;

-- name: MarkReminderSent :exec
INSERT INTO reminder_dedup (user_id, day)
VALUES (?, ?)
ON CONFLICT (user_id, day) DO NOTHING;

-- name: ReminderSentCount :one
SELECT COUNT(*) AS n
FROM reminder_dedup
WHERE user_id = ? AND day = ?;

-- name: RecordActivityDay :exec
INSERT INTO daily_activity (user_id, day)
VALUES (?, ?)
ON CONFLICT (user_id, day) DO NOTHING;

-- name: UpsertReminderSettings :exec
INSERT INTO reminder_settings (user_id, enabled, minute_of_day, timezone)
VALUES (?, ?, ?, ?)
ON CONFLICT (user_id) DO UPDATE SET
    enabled = excluded.enabled,
    minute_of_day = excluded.minute_of_day,
    timezone = excluded.timezone;

-- name: ReminderSettings :one
SELECT enabled, minute_of_day, timezone
FROM reminder_settings
WHERE user_id = ?;

-- name: ActivityDays :many
SELECT day
FROM daily_activity
WHERE user_id = ?
ORDER BY day ASC;


-- name: DeleteMilestone :execrows
DELETE FROM milestones WHERE user_id = ? AND milestone = ?;

-- name: InsertMilestone :execrows
INSERT INTO milestones(user_id, milestone, reached_at) VALUES (?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: ListMilestones :many
SELECT milestone, reached_at FROM milestones WHERE user_id = ? AND milestone <> ?;

-- name: GetWordMnemonic :one
SELECT body, created_at FROM word_mnemonics WHERE user_id = ? AND item_key = ? AND locale = ?;

-- name: SaveWordMnemonic :exec
INSERT INTO word_mnemonics(user_id, item_key, locale, body, created_at) VALUES (?, ?, ?, ?, ?)
ON CONFLICT(user_id, item_key, locale) DO UPDATE SET body = excluded.body, created_at = excluded.created_at;
