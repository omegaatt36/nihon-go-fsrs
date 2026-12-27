-- schema_current.sql is the current (post-migration) shape of every table,
-- applied directly to a genuinely fresh database by store.go's
-- applyCurrentSchema — see that function's doc
-- comment for why a fresh install skips the append-only migrations slice
-- entirely instead of creating schema.sql's pre-direction shape only to
-- immediately rebuild it via migration_add_progress_direction.sql. This
-- file must always describe the exact same shape the migrations produce
-- together; it is not itself a migration step and is deliberately left out
-- of sqlc.yaml's schema list (migration_fsrs_progress.sql already
-- type-checks queries.sql against this shape).
CREATE TABLE IF NOT EXISTS progress (
    user_id         INTEGER NOT NULL,
    item_kind       TEXT    NOT NULL, -- 'kana' | 'vocab' | 'verb' | 'particle' | 'cloze'
    item_key        TEXT    NOT NULL, -- kana: hiragana glyph / vocab & verb: "Kanji\tKana"
    direction       TEXT    NOT NULL DEFAULT '',
    state           INTEGER NOT NULL DEFAULT 0, -- fsrs.State: 0 new, 1 learning, 2 review, 3 relearning
    stability       REAL    NOT NULL DEFAULT 0, -- days for recall to decay to 90%
    difficulty      REAL    NOT NULL DEFAULT 0,
    remaining_steps INTEGER NOT NULL DEFAULT 0,
    due_at          TEXT    NOT NULL, -- RFC3339 UTC
    correct         INTEGER NOT NULL DEFAULT 0,
    wrong           INTEGER NOT NULL DEFAULT 0,
    last_seen       TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key, direction)
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS idx_progress_due
    ON progress(user_id, item_kind, due_at);

CREATE TABLE IF NOT EXISTS reminder_dedup (
    user_id INTEGER NOT NULL,
    day     TEXT    NOT NULL, -- 'YYYY-MM-DD' local calendar date
    PRIMARY KEY (user_id, day)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS daily_activity (
    user_id INTEGER NOT NULL,
    day     TEXT    NOT NULL, -- 'YYYY-MM-DD' learner-local calendar date
    PRIMARY KEY (user_id, day)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS reminder_settings (
    user_id            INTEGER PRIMARY KEY,
    enabled            INTEGER NOT NULL DEFAULT 0, -- 0/1 boolean
    minute_of_day      INTEGER NOT NULL DEFAULT 330, -- 05:30
    timezone           TEXT    NOT NULL DEFAULT 'Asia/Taipei', -- IANA zone name
    telegram           INTEGER NOT NULL DEFAULT 1 -- 0/1 boolean
);

CREATE TABLE IF NOT EXISTS word_mark (
    user_id  INTEGER NOT NULL,
    item_key TEXT    NOT NULL, -- kana: hiragana glyph / vocab & verb: "Kanji\tKana"
    mark     TEXT    NOT NULL, -- 'known' | 'weak'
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
    expires_at TEXT    NOT NULL, -- RFC3339 UTC
    id           TEXT    NOT NULL DEFAULT '', -- names the session in lists; not the cookie
    name         TEXT    NOT NULL DEFAULT '', -- the device, as its browser described itself
    created_at   TEXT    NOT NULL DEFAULT '', -- RFC3339 UTC
    last_used_at TEXT    NOT NULL DEFAULT '', -- RFC3339 UTC
    idle_seconds INTEGER NOT NULL DEFAULT 0   -- how long it outlives its last use; 0 has a fixed end
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_id ON sessions(id);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS learner_preferences (
    user_id    INTEGER PRIMARY KEY,
    settings   TEXT    NOT NULL, -- browser-owned JSON object
    prefs      TEXT    NOT NULL, -- browser-owned JSON object
    updated_at TEXT    NOT NULL -- RFC3339 UTC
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
    started_at         TEXT    NOT NULL, -- RFC3339 UTC
    model              TEXT    NOT NULL,
    system_instruction TEXT    NOT NULL,
    transcript         TEXT    NOT NULL DEFAULT '[]', -- JSON array of {role, text}
    items              TEXT    NOT NULL DEFAULT '[]', -- JSON array of the coach's vocabulary items
    review             TEXT, -- JSON review, set once
    applied_at         TEXT -- RFC3339 UTC, set once the review is written to progress
);
CREATE INDEX IF NOT EXISTS idx_live_sessions_started ON live_sessions(started_at);

CREATE TABLE IF NOT EXISTS courses (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL,
    title          TEXT    NOT NULL,
    current_lesson INTEGER NOT NULL DEFAULT 1,
    series           TEXT    NOT NULL DEFAULT '',
    volume           INTEGER NOT NULL DEFAULT 0,
    lesson_set_order INTEGER NOT NULL DEFAULT 0, -- larger is set more recently
    UNIQUE (user_id, title)
);
CREATE TABLE IF NOT EXISTS course_lessons (
    course_id INTEGER NOT NULL,
    number    INTEGER NOT NULL,
    title     TEXT    NOT NULL,
    verb_forms      TEXT NOT NULL DEFAULT '', -- space-separated drill form names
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
-- A lesson's dialogue, one row per line in the book's order.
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
    day     TEXT    NOT NULL, -- YYYY-MM-DD in the learner's zone
    count   INTEGER NOT NULL,
    PRIMARY KEY (user_id, feature, day)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS word_mnemonics (
    user_id    INTEGER NOT NULL,
    item_key   TEXT    NOT NULL,
    locale     TEXT    NOT NULL,
    body       TEXT    NOT NULL, -- JSON: tip and examples
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, item_key, locale)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS corrections (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    said       TEXT    NOT NULL, -- what the learner said
    ja         TEXT    NOT NULL, -- the more natural version, the sentence card's key
    zh         TEXT    NOT NULL, -- its meaning in the learner's language
    note       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, ja)
);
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
-- Each learner's best finished end-of-lesson check. A passed check lets the
-- learner move on before every word reaches the FSRS review state.
CREATE TABLE IF NOT EXISTS lesson_checks (
    user_id    INTEGER NOT NULL,
    course_id  INTEGER NOT NULL,
    lesson     INTEGER NOT NULL,
    correct    INTEGER NOT NULL, -- first answers right in the best finished check
    total      INTEGER NOT NULL,
    passed_at  TEXT,             -- RFC3339 UTC of the first pass; NULL until passed
    updated_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, course_id, lesson)
) WITHOUT ROWID;
-- Sentence cards an AI assistant suggested, waiting for the learner to add
-- or dismiss them in the app.
CREATE TABLE IF NOT EXISTS card_suggestions (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL,
    source     TEXT    NOT NULL, -- the assistant's name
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
-- One-time sign-in codes, so a command run beside the server can issue one.
-- code_hash is the SHA-256 of the code; a learner has at most one pending.
CREATE TABLE IF NOT EXISTS sign_in_codes (
    user_id    INTEGER PRIMARY KEY,
    code_hash  TEXT    NOT NULL UNIQUE,
    expires_at TEXT    NOT NULL -- RFC3339 UTC
);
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
-- New items a learner asked for beyond their daily limit, for one day only. The
-- saved limit in daily_plan_settings does not change.
CREATE TABLE IF NOT EXISTS daily_plan_extras (
    user_id INTEGER PRIMARY KEY,
    day     TEXT    NOT NULL, -- the learner's local date the extra items belong to
    extra   INTEGER NOT NULL
);
-- Texts only their learner reads: pasted ones, and ones the AI wrote for them.
CREATE TABLE IF NOT EXISTS own_texts (
    id         INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused, as devices keep reading progress under it
    user_id    INTEGER NOT NULL,
    title      TEXT    NOT NULL,
    sentences  TEXT    NOT NULL, -- one per line
    meanings   TEXT    NOT NULL, -- one translation per line; empty without translations
    by_ai      INTEGER NOT NULL, -- 0/1 boolean
    created_at TEXT    NOT NULL, -- RFC3339 UTC
    known_pct  INTEGER           -- share of its words mastered when it was saved; NULL if not measured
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
