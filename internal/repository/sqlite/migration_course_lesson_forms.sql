-- The conjugation forms a textbook lesson teaches, space-separated drill
-- form names; empty when the course file names none.
ALTER TABLE course_lessons ADD COLUMN verb_forms TEXT NOT NULL DEFAULT '';
ALTER TABLE course_lessons ADD COLUMN adjective_forms TEXT NOT NULL DEFAULT '';
