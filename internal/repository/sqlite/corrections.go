package sqlite

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.CorrectionStore = (*Store)(nil)

// SaveCorrection keeps one correction per corrected sentence: saving the same
// sentence again replaces what was said, its meaning and note, and keeps the
// first save's time.
func (s *Store) SaveCorrection(ctx context.Context, userID int64, c domain.Correction) (domain.Correction, error) {
	var created string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO corrections(user_id, said, ja, zh, note, created_at) VALUES(?,?,?,?,?,?)
		 ON CONFLICT(user_id, ja) DO UPDATE SET said=excluded.said, zh=excluded.zh, note=excluded.note
		 RETURNING id, created_at`,
		userID, c.Said, c.Target, c.Meaning, c.Note, formatTime(c.Created)).Scan(&c.ID, &created)
	if err != nil {
		return domain.Correction{}, fmt.Errorf("sqlite: save correction: %w", err)
	}
	if c.Created, err = parseTime(created); err != nil {
		return domain.Correction{}, fmt.Errorf("sqlite: correction time: %w", err)
	}
	return c, nil
}

func (s *Store) Corrections(ctx context.Context, userID int64) ([]domain.Correction, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, said, ja, zh, note, created_at FROM corrections WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list corrections: %w", err)
	}
	defer rows.Close()
	var out []domain.Correction
	for rows.Next() {
		var c domain.Correction
		var created string
		if err := rows.Scan(&c.ID, &c.Said, &c.Target, &c.Meaning, &c.Note, &created); err != nil {
			return nil, fmt.Errorf("sqlite: scan correction: %w", err)
		}
		if c.Created, err = parseTime(created); err != nil {
			return nil, fmt.Errorf("sqlite: correction time: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list corrections: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteCorrection(ctx context.Context, userID, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM corrections WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete correction: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: delete correction: %w", err)
	}
	return n > 0, nil
}
