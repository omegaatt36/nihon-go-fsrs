-- Sessions survive restarts. token_hash is the SHA-256 of the cookie value,
-- so a leaked database file cannot be replayed as a login.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    expires_at TEXT    NOT NULL -- RFC3339 UTC
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
