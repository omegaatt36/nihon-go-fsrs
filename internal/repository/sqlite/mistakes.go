package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.MistakeStore = (*Store)(nil)

const (
	// mistakeRetention is how long a wrong answer is kept for the coach.
	mistakeRetention = 90 * 24 * time.Hour
	// maxMistakesRead caps one read, newest first.
	maxMistakesRead = 500
)

// SaveMistake records m, ignoring a request ID saved before, and drops the
// learner's mistakes older than mistakeRetention.
func (s *Store) SaveMistake(ctx context.Context, userID int64, requestID string, m domain.MistakeRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin save mistake: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO answer_mistakes(user_id, request_id, item_kind, item_key, direction, expected, picked, answered_at) VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT DO NOTHING`,
		userID, requestID, string(m.Kind), m.Key, m.Direction, m.Expected, m.Picked, formatTime(m.At)); err != nil {
		return fmt.Errorf("sqlite: save mistake: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM answer_mistakes WHERE user_id=? AND answered_at<?`, userID, formatTime(m.At.Add(-mistakeRetention))); err != nil {
		return fmt.Errorf("sqlite: prune mistakes: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit save mistake: %w", err)
	}
	return nil
}

func (s *Store) MistakesSince(ctx context.Context, userID int64, since time.Time) ([]domain.MistakeRecord, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT item_kind, item_key, direction, expected, picked, answered_at FROM answer_mistakes
		 WHERE user_id=? AND answered_at>=? ORDER BY answered_at DESC LIMIT ?`,
		userID, formatTime(since), maxMistakesRead)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list mistakes: %w", err)
	}
	defer rows.Close()
	var out []domain.MistakeRecord
	for rows.Next() {
		var m domain.MistakeRecord
		var kind, at string
		if err := rows.Scan(&kind, &m.Key, &m.Direction, &m.Expected, &m.Picked, &at); err != nil {
			return nil, fmt.Errorf("sqlite: scan mistake: %w", err)
		}
		m.Kind = study.ItemKind(kind)
		if m.At, err = parseTime(at); err != nil {
			return nil, fmt.Errorf("sqlite: mistake time: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list mistakes: %w", err)
	}
	return out, nil
}
