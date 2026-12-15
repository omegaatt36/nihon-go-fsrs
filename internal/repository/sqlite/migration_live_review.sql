ALTER TABLE live_sessions ADD COLUMN items TEXT NOT NULL DEFAULT '[]'; -- JSON array of the coach's vocabulary items
ALTER TABLE live_sessions ADD COLUMN review TEXT; -- JSON review, set once
ALTER TABLE live_sessions ADD COLUMN applied_at TEXT; -- RFC3339 UTC, set once the review is written to progress
