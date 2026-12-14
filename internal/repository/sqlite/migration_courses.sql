CREATE TABLE IF NOT EXISTS courses (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL,
    title          TEXT    NOT NULL,
    current_lesson INTEGER NOT NULL DEFAULT 1,
    UNIQUE (user_id, title)
);
CREATE TABLE IF NOT EXISTS course_lessons (
    course_id INTEGER NOT NULL,
    number    INTEGER NOT NULL,
    title     TEXT    NOT NULL,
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
