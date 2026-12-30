-- Outside sign-ins, such as Google, linked to a learner's account. label is
-- the email address the provider gave, only to tell links apart.
CREATE TABLE IF NOT EXISTS identities (
    id        INTEGER PRIMARY KEY,
    user_id   INTEGER NOT NULL,
    issuer    TEXT    NOT NULL,
    subject   TEXT    NOT NULL,
    label     TEXT    NOT NULL,
    linked_at TEXT    NOT NULL, -- RFC3339 UTC
    UNIQUE (issuer, subject)
);
CREATE INDEX IF NOT EXISTS idx_identities_user ON identities(user_id);
