package sqlite

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.OnyomiGuessStore = (*Store)(nil)

func (s *Store) SaveOnyomiGuess(ctx context.Context, userID int64, g domain.OnyomiGuess) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO onyomi_guesses(user_id, kanji, rule, taught, correct, guessed_at) VALUES(?,?,?,?,?,?)
		 ON CONFLICT (user_id, kanji) DO NOTHING`,
		userID, g.Char, g.Rule, g.Taught, g.Correct, formatTime(g.At)); err != nil {
		return fmt.Errorf("sqlite: save on'yomi guess: %w", err)
	}
	return nil
}

func (s *Store) OnyomiGuesses(ctx context.Context, userID int64) ([]domain.OnyomiGuess, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT kanji, rule, taught, correct, guessed_at FROM onyomi_guesses WHERE user_id=? ORDER BY guessed_at, kanji`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list on'yomi guesses: %w", err)
	}
	defer rows.Close()
	var out []domain.OnyomiGuess
	for rows.Next() {
		var g domain.OnyomiGuess
		var at string
		if err := rows.Scan(&g.Char, &g.Rule, &g.Taught, &g.Correct, &at); err != nil {
			return nil, fmt.Errorf("sqlite: scan on'yomi guess: %w", err)
		}
		if g.At, err = parseTime(at); err != nil {
			return nil, fmt.Errorf("sqlite: on'yomi guess time: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list on'yomi guesses: %w", err)
	}
	return out, nil
}
