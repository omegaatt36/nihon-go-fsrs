CREATE TABLE IF NOT EXISTS live_sessions (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id            INTEGER NOT NULL,
    started_at         TEXT    NOT NULL, -- RFC3339 UTC
    model              TEXT    NOT NULL,
    system_instruction TEXT    NOT NULL,
    transcript         TEXT    NOT NULL DEFAULT '[]' -- JSON array of {role, text}
);
CREATE INDEX IF NOT EXISTS idx_live_sessions_started ON live_sessions(started_at);
