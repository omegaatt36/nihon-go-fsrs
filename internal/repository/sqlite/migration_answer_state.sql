-- The FSRS state each answer left its card in, so the time a card entered
-- review can be read back. Answers stored before this column stay NULL.
ALTER TABLE answer_history ADD COLUMN state_after INTEGER;
