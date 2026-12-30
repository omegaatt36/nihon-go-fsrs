package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

var _ learner.MistakeStore = (*Store)(nil)

const (
	mistakeRetention = 90 * 24 * time.Hour
	maxMistakesRead  = 500
)

func (s *Store) SaveMistake(ctx context.Context, userID int64, requestID string, m learner.Mistake) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin save mistake: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO answer_mistakes(user_id, request_id, item_kind, item_key, direction, expected, picked, answered_at) VALUES(?,?,?,?,?,?,?,?)
		 ON CONFLICT DO NOTHING`,
		userID, requestID, string(m.Kind), m.Key, m.Direction, m.Expected, m.Picked, FormatTime(m.At)); err != nil {
		return fmt.Errorf("sqlite: save mistake: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM answer_mistakes WHERE user_id=? AND answered_at<?`, userID, FormatTime(m.At.Add(-mistakeRetention))); err != nil {
		return fmt.Errorf("sqlite: prune mistakes: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit save mistake: %w", err)
	}
	return nil
}

func (s *Store) MistakesSince(ctx context.Context, userID int64, since time.Time) ([]learner.Mistake, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT item_kind, item_key, direction, expected, picked, answered_at FROM answer_mistakes
		 WHERE user_id=? AND answered_at>=? ORDER BY answered_at DESC LIMIT ?`,
		userID, FormatTime(since), maxMistakesRead)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list mistakes: %w", err)
	}
	defer rows.Close()
	var out []learner.Mistake
	for rows.Next() {
		var m learner.Mistake
		var kind, at string
		if err := rows.Scan(&kind, &m.Key, &m.Direction, &m.Expected, &m.Picked, &at); err != nil {
			return nil, fmt.Errorf("sqlite: scan mistake: %w", err)
		}
		m.Kind = study.ItemKind(kind)
		if m.At, err = ParseTime(at); err != nil {
			return nil, fmt.Errorf("sqlite: mistake time: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list mistakes: %w", err)
	}
	return out, nil
}
