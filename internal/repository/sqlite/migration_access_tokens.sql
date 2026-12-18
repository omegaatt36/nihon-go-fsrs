-- Tokens that let an AI assistant read a learner's progress. token_hash is
-- the SHA-256 of the secret, so a leaked database file cannot be replayed.
CREATE TABLE IF NOT EXISTS access_tokens (
    id           TEXT    PRIMARY KEY,
    token_hash   TEXT    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL,
    name         TEXT    NOT NULL,
    scope        TEXT    NOT NULL,
    client_id    TEXT    NOT NULL DEFAULT '', -- empty for a personal token
    created_at   TEXT    NOT NULL,             -- RFC3339 UTC
    expires_at   TEXT,                         -- RFC3339 UTC; NULL never expires
    last_used_at TEXT                          -- RFC3339 UTC; NULL never used
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_access_tokens_user ON access_tokens(user_id);
