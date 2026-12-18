CREATE TABLE IF NOT EXISTS course_dialogue (
    course_id     INTEGER NOT NULL,
    lesson_number INTEGER NOT NULL,
    position      INTEGER NOT NULL,
    speaker       TEXT    NOT NULL DEFAULT '',
    ja            TEXT    NOT NULL,
    zh            TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (course_id, lesson_number, position)
) WITHOUT ROWID;
