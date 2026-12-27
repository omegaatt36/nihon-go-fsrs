-- The first guess at each kanji a learner had not studied, in the on'yomi drill.
-- taught says whether they had been shown the rule by then, so the share of right
-- guesses before and after can be compared.
CREATE TABLE IF NOT EXISTS onyomi_guesses (
    user_id INTEGER NOT NULL,
    kanji TEXT NOT NULL,
    rule TEXT NOT NULL,
    taught INTEGER NOT NULL,
    correct INTEGER NOT NULL,
    guessed_at TEXT NOT NULL,
    PRIMARY KEY (user_id, kanji)
) WITHOUT ROWID;
