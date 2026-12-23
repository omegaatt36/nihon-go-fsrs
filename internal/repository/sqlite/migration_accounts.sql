-- What the admin decided about accounts. An account without a row follows the
-- server's settings; approved_at is NULL for one only the allowlist lets in.
CREATE TABLE IF NOT EXISTS accounts (
    user_id      INTEGER PRIMARY KEY,
    approved_at  TEXT,             -- RFC3339 UTC
    suspended_at TEXT,             -- RFC3339 UTC; NULL unless shut out
    ai           INTEGER NOT NULL, -- 0/1 boolean
    audio        INTEGER NOT NULL  -- 0/1 boolean
);
-- People who asked to join with an outside sign-in. They have no account until
-- a request is approved, which deletes it from here.
CREATE TABLE IF NOT EXISTS join_requests (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    issuer         TEXT    NOT NULL,
    subject        TEXT    NOT NULL,
    email          TEXT    NOT NULL,
    email_verified INTEGER NOT NULL, -- 0/1 boolean
    requested_at   TEXT    NOT NULL, -- RFC3339 UTC
    declined_at    TEXT,             -- RFC3339 UTC; NULL while it waits
    UNIQUE (issuer, subject)
);
-- The admin's decisions, for looking back at who let whom in.
CREATE TABLE IF NOT EXISTS access_events (
    id       INTEGER PRIMARY KEY,
    at       TEXT    NOT NULL, -- RFC3339 UTC
    admin_id INTEGER NOT NULL,
    action   TEXT    NOT NULL,
    user_id  INTEGER NOT NULL, -- 0 for a declined request
    label    TEXT    NOT NULL  -- email address of an answered request
);
