package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// LearnedAt maps each item of kind whose every direction is in review to the
// time its last direction entered review. An item is left out when the history
// cannot tell: it entered review before answers recorded their state.
func (s *Store) LearnedAt(ctx context.Context, userID int64, kind study.ItemKind) (map[string]time.Time, error) {
	learned, err := s.LearnedKeys(ctx, userID, kind)
	if err != nil {
		return nil, err
	}
	if len(learned) == 0 {
		return map[string]time.Time{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT item_key,direction,answered_at,state_after FROM answer_history WHERE user_id=? AND item_kind=? ORDER BY id`, userID, string(kind))
	if err != nil {
		return nil, fmt.Errorf("sqlite: query learned times: %w", err)
	}
	defer rows.Close()

	type card struct{ key, direction string }
	type entry struct {
		// known is false once a stored answer has no state: the card's state
		// before the next answer is then unknown.
		known   bool
		state   fsrs.State
		entered time.Time
	}
	cards := make(map[card]*entry)
	for rows.Next() {
		var key, direction, answered string
		var state sql.NullInt64
		if err := rows.Scan(&key, &direction, &answered, &state); err != nil {
			return nil, fmt.Errorf("sqlite: scan learned times: %w", err)
		}
		if _, ok := learned[key]; !ok {
			continue
		}
		c := card{key, direction}
		e, ok := cards[c]
		if !ok {
			e = &entry{known: true, state: fsrs.New}
			cards[c] = e
		}
		if !state.Valid {
			e.known, e.entered = false, time.Time{}
			continue
		}
		next := fsrs.State(state.Int64)
		switch {
		case next != fsrs.Review:
			e.entered = time.Time{}
		case e.known && e.state != fsrs.Review:
			at, err := parseTime(answered)
			if err != nil {
				return nil, fmt.Errorf("sqlite: parse answer time %q: %w", answered, err)
			}
			e.entered = at
		}
		e.known, e.state = true, next
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: read learned times: %w", err)
	}

	// A direction with no known entry time entered review earlier than any
	// direction that has one, so the item's time is the latest known one.
	out := make(map[string]time.Time, len(learned))
	for c, e := range cards {
		if e.entered.IsZero() {
			continue
		}
		if at, ok := out[c.key]; !ok || e.entered.After(at) {
			out[c.key] = e.entered
		}
	}
	return out, nil
}
