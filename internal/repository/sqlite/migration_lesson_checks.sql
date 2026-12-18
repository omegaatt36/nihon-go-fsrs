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
