-- Sessions name their device, so a learner can see and revoke each one, and
-- may renew while in use. Sessions from before keep their fixed end.
ALTER TABLE sessions ADD COLUMN id TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN created_at TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN last_used_at TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN idle_seconds INTEGER NOT NULL DEFAULT 0;
UPDATE sessions SET
    id = lower(hex(randomblob(8))),
    created_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now'),
    last_used_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now');
CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_id ON sessions(id);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
