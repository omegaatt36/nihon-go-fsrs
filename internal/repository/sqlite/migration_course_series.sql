-- Textbook series: a course may name its series and volume, and the course
-- whose lesson the learner set most recently is the volume they are in.
ALTER TABLE courses ADD COLUMN series TEXT NOT NULL DEFAULT '';
ALTER TABLE courses ADD COLUMN volume INTEGER NOT NULL DEFAULT 0;
ALTER TABLE courses ADD COLUMN lesson_set_order INTEGER NOT NULL DEFAULT 0;
