-- Standing permissions learners gave AI apps through OAuth. refresh_hash is
-- the SHA-256 of the current refresh token; each refresh replaces it.
CREATE TABLE IF NOT EXISTS oauth_grants (
    id           TEXT    PRIMARY KEY,
    refresh_hash TEXT    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL,
    client_id    TEXT    NOT NULL, -- URL of the client metadata document
    client_name  TEXT    NOT NULL,
    scope        TEXT    NOT NULL,
    resource     TEXT    NOT NULL, -- MCP server URL the tokens are for
    created_at   TEXT    NOT NULL, -- RFC3339 UTC
    expires_at   TEXT    NOT NULL, -- RFC3339 UTC
    last_used_at TEXT    NOT NULL  -- RFC3339 UTC
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_oauth_grants_user ON oauth_grants(user_id);
