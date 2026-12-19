package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.CardSuggestionStore = (*Store)(nil)

// SuggestCard keeps one suggestion per sentence: suggesting the same sentence
// again replaces its other fields and keeps the first suggestion's time. The
// count and the insert share a transaction, so two assistants cannot both
// take the last free place.
func (s *Store) SuggestCard(ctx context.Context, userID int64, c domain.CardSuggestion) (domain.CardSuggestion, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CardSuggestion{}, false, fmt.Errorf("sqlite: begin card suggestion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var others int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM card_suggestions WHERE user_id=? AND ja<>?`, userID, c.Target).Scan(&others); err != nil {
		return domain.CardSuggestion{}, false, fmt.Errorf("sqlite: count card suggestions: %w", err)
	}
	if others >= domain.MaxCardSuggestions {
		return domain.CardSuggestion{}, false, nil
	}
	var created string
	err = tx.QueryRowContext(ctx,
		`INSERT INTO card_suggestions(user_id, source, said, ja, zh, note, created_at) VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(user_id, ja) DO UPDATE SET source=excluded.source, said=excluded.said, zh=excluded.zh, note=excluded.note
		 RETURNING id, created_at`,
		userID, c.Source, c.Said, c.Target, c.Meaning, c.Note, formatTime(c.Created)).Scan(&c.ID, &created)
	if err != nil {
		return domain.CardSuggestion{}, false, fmt.Errorf("sqlite: save card suggestion: %w", err)
	}
	if c.Created, err = parseTime(created); err != nil {
		return domain.CardSuggestion{}, false, fmt.Errorf("sqlite: card suggestion time: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.CardSuggestion{}, false, fmt.Errorf("sqlite: commit card suggestion: %w", err)
	}
	return c, true, nil
}

func (s *Store) CardSuggestions(ctx context.Context, userID int64) ([]domain.CardSuggestion, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source, said, ja, zh, note, created_at FROM card_suggestions WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list card suggestions: %w", err)
	}
	defer rows.Close()
	var out []domain.CardSuggestion
	for rows.Next() {
		c, err := scanCardSuggestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list card suggestions: %w", err)
	}
	return out, nil
}

func (s *Store) TakeCardSuggestion(ctx context.Context, userID, id int64) (domain.CardSuggestion, bool, error) {
	row := s.db.QueryRowContext(ctx,
		`DELETE FROM card_suggestions WHERE user_id=? AND id=? RETURNING id, source, said, ja, zh, note, created_at`, userID, id)
	c, err := scanCardSuggestion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CardSuggestion{}, false, nil
	}
	if err != nil {
		return domain.CardSuggestion{}, false, err
	}
	return c, true, nil
}

func scanCardSuggestion(row interface{ Scan(dest ...any) error }) (domain.CardSuggestion, error) {
	var c domain.CardSuggestion
	var created string
	if err := row.Scan(&c.ID, &c.Source, &c.Said, &c.Target, &c.Meaning, &c.Note, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return c, err
		}
		return c, fmt.Errorf("sqlite: scan card suggestion: %w", err)
	}
	var err error
	if c.Created, err = parseTime(created); err != nil {
		return c, fmt.Errorf("sqlite: card suggestion time: %w", err)
	}
	return c, nil
}
