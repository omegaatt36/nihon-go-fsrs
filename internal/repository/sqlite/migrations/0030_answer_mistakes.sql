-- Recent wrong first answers, so recurring mistakes can be coached. The
-- request ID makes an answer sent again after a lost response count once.
CREATE TABLE IF NOT EXISTS answer_mistakes (
    user_id     INTEGER NOT NULL,
    request_id  TEXT    NOT NULL,
    item_kind   TEXT    NOT NULL,
    item_key    TEXT    NOT NULL,
    direction   TEXT    NOT NULL,
    expected    TEXT    NOT NULL,
    picked      TEXT    NOT NULL,
    answered_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, request_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_answer_mistakes_user_time ON answer_mistakes(user_id, answered_at);
