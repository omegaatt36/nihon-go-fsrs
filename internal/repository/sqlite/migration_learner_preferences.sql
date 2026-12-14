CREATE TABLE IF NOT EXISTS learner_preferences (
    user_id    INTEGER PRIMARY KEY,
    settings   TEXT    NOT NULL, -- browser-owned JSON object
    prefs      TEXT    NOT NULL, -- browser-owned JSON object
    updated_at TEXT    NOT NULL -- RFC3339 UTC
);
