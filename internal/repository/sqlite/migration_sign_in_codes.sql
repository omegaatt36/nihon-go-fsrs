-- One-time sign-in codes, so a command run beside the server can issue one.
-- code_hash is the SHA-256 of the code; a learner has at most one pending.
CREATE TABLE IF NOT EXISTS sign_in_codes (
    user_id    INTEGER PRIMARY KEY,
    code_hash  TEXT    NOT NULL UNIQUE,
    expires_at TEXT    NOT NULL -- RFC3339 UTC
);
