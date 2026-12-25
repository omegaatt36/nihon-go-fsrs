-- How much of a text the learner could read when they saved it, to show what they
-- have gained since. NULL for a text saved before this was measured.
ALTER TABLE own_texts ADD COLUMN known_pct INTEGER;
