-- Browser notifications. A subscription belongs to the signed-in device that
-- asked for it, and goes when that session ends, however it ends.
CREATE TABLE IF NOT EXISTS push_subscriptions (
    session_id TEXT    PRIMARY KEY, -- sessions.id
    user_id    INTEGER NOT NULL,
    endpoint   TEXT    NOT NULL UNIQUE,
    p256dh     BLOB    NOT NULL,
    auth       BLOB    NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user ON push_subscriptions(user_id);
CREATE TRIGGER IF NOT EXISTS push_subscriptions_end AFTER DELETE ON sessions
BEGIN
    DELETE FROM push_subscriptions WHERE session_id = OLD.id;
END;

-- The private key that identifies this server to push services. Subscriptions
-- are tied to it, so it is made once and kept.
CREATE TABLE IF NOT EXISTS push_key (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    private_key BLOB    NOT NULL
);

-- Learners who had reminders before browser notifications keep them on Telegram.
ALTER TABLE reminder_settings ADD COLUMN telegram INTEGER NOT NULL DEFAULT 1;
