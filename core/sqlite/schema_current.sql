CREATE TABLE IF NOT EXISTS progress (
    user_id         INTEGER NOT NULL,
    item_kind       TEXT    NOT NULL,
    item_key        TEXT    NOT NULL,
    direction       TEXT    NOT NULL DEFAULT '',
    state           INTEGER NOT NULL DEFAULT 0,
    stability       REAL    NOT NULL DEFAULT 0,
    difficulty      REAL    NOT NULL DEFAULT 0,
    remaining_steps INTEGER NOT NULL DEFAULT 0,
    due_at          TEXT    NOT NULL,
    correct         INTEGER NOT NULL DEFAULT 0,
    wrong           INTEGER NOT NULL DEFAULT 0,
    last_seen       TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key, direction)
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS idx_progress_due
    ON progress(user_id, item_kind, due_at);

CREATE TABLE IF NOT EXISTS reminder_dedup (
    user_id INTEGER NOT NULL,
    day     TEXT    NOT NULL,
    PRIMARY KEY (user_id, day)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS daily_activity (
    user_id INTEGER NOT NULL,
    day     TEXT    NOT NULL,
    PRIMARY KEY (user_id, day)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS reminder_settings (
    user_id            INTEGER PRIMARY KEY,
    enabled            INTEGER NOT NULL DEFAULT 0,
    minute_of_day      INTEGER NOT NULL DEFAULT 330,
    timezone           TEXT    NOT NULL DEFAULT 'Asia/Taipei',
    telegram           INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS word_mark (
    user_id  INTEGER NOT NULL,
    item_key TEXT    NOT NULL,
    mark     TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_key)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS answer_history (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL,
    item_kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    direction TEXT NOT NULL,
    answered_at TEXT NOT NULL,
    previous_at TEXT,
    correct INTEGER NOT NULL,
    input_mode INTEGER NOT NULL,
    is_new INTEGER NOT NULL,
    state_after INTEGER
);
CREATE INDEX IF NOT EXISTS idx_answer_history_user_time ON answer_history(user_id, answered_at);
CREATE INDEX IF NOT EXISTS idx_answer_history_card ON answer_history(user_id, item_kind, item_key, direction, id);
CREATE TABLE IF NOT EXISTS daily_plan_settings (
    user_id INTEGER PRIMARY KEY,
    new_limit INTEGER NOT NULL DEFAULT 5,
    timezone TEXT NOT NULL DEFAULT 'Asia/Taipei'
);
CREATE TABLE IF NOT EXISTS daily_plan_introductions (
    user_id INTEGER NOT NULL,
    item_kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    day TEXT NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_daily_plan_introductions_day ON daily_plan_introductions(user_id, day);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    expires_at TEXT    NOT NULL,
    id           TEXT    NOT NULL DEFAULT '',
    name         TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL DEFAULT '',
    last_used_at TEXT    NOT NULL DEFAULT '',
    idle_seconds INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_id ON sessions(id);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS learner_preferences (
    user_id    INTEGER PRIMARY KEY,
    settings   TEXT    NOT NULL,
    prefs      TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS answer_receipts (
    user_id INTEGER NOT NULL,
    request_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    PRIMARY KEY (user_id, request_id)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS live_sessions (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id            INTEGER NOT NULL,
    started_at         TEXT    NOT NULL,
    model              TEXT    NOT NULL,
    system_instruction TEXT    NOT NULL,
    transcript         TEXT    NOT NULL DEFAULT '[]',
    items              TEXT    NOT NULL DEFAULT '[]',
    review             TEXT,
    applied_at         TEXT
);
CREATE INDEX IF NOT EXISTS idx_live_sessions_started ON live_sessions(started_at);

CREATE TABLE IF NOT EXISTS courses (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL,
    title          TEXT    NOT NULL,
    current_lesson INTEGER NOT NULL DEFAULT 1,
    series           TEXT    NOT NULL DEFAULT '',
    volume           INTEGER NOT NULL DEFAULT 0,
    lesson_set_order INTEGER NOT NULL DEFAULT 0,
    UNIQUE (user_id, title)
);
CREATE TABLE IF NOT EXISTS course_lessons (
    course_id INTEGER NOT NULL,
    number    INTEGER NOT NULL,
    title     TEXT    NOT NULL,
    verb_forms      TEXT NOT NULL DEFAULT '',
    adjective_forms TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (course_id, number)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS course_entries (
    course_id     INTEGER NOT NULL,
    lesson_number INTEGER NOT NULL,
    position      INTEGER NOT NULL,
    word          TEXT    NOT NULL,
    reading       TEXT    NOT NULL,
    meaning       TEXT    NOT NULL,
    pos           TEXT    NOT NULL DEFAULT '',
    item_key      TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (course_id, lesson_number, position)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS course_examples (
    course_id     INTEGER NOT NULL,
    lesson_number INTEGER NOT NULL,
    position      INTEGER NOT NULL,
    ja            TEXT    NOT NULL,
    zh            TEXT    NOT NULL,
    PRIMARY KEY (course_id, lesson_number, position)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS course_dialogue (
    course_id     INTEGER NOT NULL,
    lesson_number INTEGER NOT NULL,
    position      INTEGER NOT NULL,
    speaker       TEXT    NOT NULL DEFAULT '',
    ja            TEXT    NOT NULL,
    zh            TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (course_id, lesson_number, position)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS ai_usage (
    user_id INTEGER NOT NULL,
    feature TEXT    NOT NULL,
    day     TEXT    NOT NULL,
    count   INTEGER NOT NULL,
    PRIMARY KEY (user_id, feature, day)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS word_mnemonics (
    user_id    INTEGER NOT NULL,
    item_key   TEXT    NOT NULL,
    locale     TEXT    NOT NULL,
    body       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_key, locale)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS corrections (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    said       TEXT    NOT NULL,
    ja         TEXT    NOT NULL,
    zh         TEXT    NOT NULL,
    note       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, ja)
);
CREATE TABLE IF NOT EXISTS access_tokens (
    id           TEXT    PRIMARY KEY,
    token_hash   TEXT    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL,
    name         TEXT    NOT NULL,
    scope        TEXT    NOT NULL,
    client_id    TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    expires_at   TEXT,
    last_used_at TEXT
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_access_tokens_user ON access_tokens(user_id);
CREATE TABLE IF NOT EXISTS oauth_grants (
    id           TEXT    PRIMARY KEY,
    refresh_hash TEXT    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL,
    client_id    TEXT    NOT NULL,
    client_name  TEXT    NOT NULL,
    scope        TEXT    NOT NULL,
    resource     TEXT    NOT NULL,
    created_at   TEXT    NOT NULL,
    expires_at   TEXT    NOT NULL,
    last_used_at TEXT    NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_oauth_grants_user ON oauth_grants(user_id);
CREATE TABLE IF NOT EXISTS lesson_checks (
    user_id    INTEGER NOT NULL,
    course_id  INTEGER NOT NULL,
    lesson     INTEGER NOT NULL,
    correct    INTEGER NOT NULL,
    total      INTEGER NOT NULL,
    passed_at  TEXT,
    updated_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, course_id, lesson)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS card_suggestions (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    source     TEXT    NOT NULL,
    said       TEXT    NOT NULL,
    ja         TEXT    NOT NULL,
    zh         TEXT    NOT NULL,
    note       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, ja)
);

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

CREATE TABLE IF NOT EXISTS milestones (
    user_id    INTEGER NOT NULL,
    milestone  TEXT    NOT NULL,
    reached_at TEXT,
    PRIMARY KEY (user_id, milestone)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS sign_in_codes (
    user_id    INTEGER PRIMARY KEY,
    code_hash  TEXT    NOT NULL UNIQUE,
    expires_at TEXT    NOT NULL
);
CREATE TABLE IF NOT EXISTS identities (
    id        INTEGER PRIMARY KEY,
    user_id   INTEGER NOT NULL,
    issuer    TEXT    NOT NULL,
    subject   TEXT    NOT NULL,
    label     TEXT    NOT NULL,
    linked_at TEXT    NOT NULL,
    UNIQUE (issuer, subject)
);
CREATE INDEX IF NOT EXISTS idx_identities_user ON identities(user_id);
CREATE TABLE IF NOT EXISTS push_subscriptions (
    session_id TEXT    PRIMARY KEY,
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

CREATE TABLE IF NOT EXISTS push_key (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    private_key BLOB    NOT NULL
);
CREATE TABLE IF NOT EXISTS accounts (
    user_id      INTEGER PRIMARY KEY,
    approved_at  TEXT,
    suspended_at TEXT,
    ai           INTEGER NOT NULL,
    audio        INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS join_requests (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    issuer         TEXT    NOT NULL,
    subject        TEXT    NOT NULL,
    email          TEXT    NOT NULL,
    email_verified INTEGER NOT NULL,
    requested_at   TEXT    NOT NULL,
    declined_at    TEXT,
    UNIQUE (issuer, subject)
);
CREATE TABLE IF NOT EXISTS access_events (
    id       INTEGER PRIMARY KEY,
    at       TEXT    NOT NULL,
    admin_id INTEGER NOT NULL,
    action   TEXT    NOT NULL,
    user_id  INTEGER NOT NULL,
    label    TEXT    NOT NULL
);
CREATE TABLE IF NOT EXISTS daily_plan_extras (
    user_id INTEGER PRIMARY KEY,
    day     TEXT    NOT NULL,
    extra   INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS own_texts (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL,
    title      TEXT    NOT NULL,
    sentences  TEXT    NOT NULL,
    meanings   TEXT    NOT NULL,
    by_ai      INTEGER NOT NULL,
    created_at TEXT    NOT NULL,
    known_pct  INTEGER
);
CREATE INDEX IF NOT EXISTS own_texts_user ON own_texts(user_id);
CREATE TABLE IF NOT EXISTS card_rests (
    user_id INTEGER NOT NULL,
    item_kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    direction TEXT NOT NULL,
    rested_until TEXT NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key, direction)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS onyomi_guesses (
    user_id INTEGER NOT NULL,
    kanji TEXT NOT NULL,
    rule TEXT NOT NULL,
    taught INTEGER NOT NULL,
    correct INTEGER NOT NULL,
    guessed_at TEXT NOT NULL,
    PRIMARY KEY (user_id, kanji)
) WITHOUT ROWID;

PRAGMA application_id = 0x4E474653;
