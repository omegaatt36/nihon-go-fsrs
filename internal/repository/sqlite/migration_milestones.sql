-- The milestones each learner has reached, with the time each was first
-- reached. reached_at is NULL for those reached before milestones were kept.
CREATE TABLE IF NOT EXISTS milestones (
    user_id    INTEGER NOT NULL,
    milestone  TEXT    NOT NULL,
    reached_at TEXT,
    PRIMARY KEY (user_id, milestone)
) WITHOUT ROWID;

-- Learners with progress already get a marker, so their first milestones are
-- kept without a time instead of being announced as reached today.
INSERT OR IGNORE INTO milestones(user_id, milestone, reached_at)
SELECT DISTINCT user_id, 'backfill', NULL FROM progress;
