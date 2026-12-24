-- card_rests holds when a card's latest rest ends or ended. The due time in
-- progress already keeps a resting card out of the queue; this says why, and
-- which misses are too old to count toward the next rest.
CREATE TABLE IF NOT EXISTS card_rests (
    user_id INTEGER NOT NULL,
    item_kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    direction TEXT NOT NULL,
    rested_until TEXT NOT NULL,
    PRIMARY KEY (user_id, item_kind, item_key, direction)
) WITHOUT ROWID;
