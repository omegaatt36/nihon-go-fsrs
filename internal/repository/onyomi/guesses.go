package onyomi

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
)

type Guesses struct{ db *sql.DB }

var _ domain.OnyomiGuessStore = (*Guesses)(nil)

func NewGuesses(store *sqlite.Store) *Guesses {
	store.ClearOnReset(domain.ItemOnyomi, "onyomi_guesses")
	return &Guesses{db: store.DB()}
}

func (s *Guesses) SaveOnyomiGuess(ctx context.Context, userID int64, g domain.OnyomiGuess) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO onyomi_guesses(user_id, kanji, rule, taught, correct, guessed_at) VALUES(?,?,?,?,?,?)
		 ON CONFLICT (user_id, kanji) DO NOTHING`,
		userID, g.Char, g.Rule, g.Taught, g.Correct, sqlite.FormatTime(g.At)); err != nil {
		return fmt.Errorf("save on'yomi guess: %w", err)
	}
	return nil
}

func (s *Guesses) OnyomiGuesses(ctx context.Context, userID int64) ([]domain.OnyomiGuess, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT kanji, rule, taught, correct, guessed_at FROM onyomi_guesses WHERE user_id=? ORDER BY guessed_at, kanji`, userID)
	if err != nil {
		return nil, fmt.Errorf("list on'yomi guesses: %w", err)
	}
	defer rows.Close()
	var out []domain.OnyomiGuess
	for rows.Next() {
		var g domain.OnyomiGuess
		var at string
		if err := rows.Scan(&g.Char, &g.Rule, &g.Taught, &g.Correct, &at); err != nil {
			return nil, fmt.Errorf("scan on'yomi guess: %w", err)
		}
		if g.At, err = sqlite.ParseTime(at); err != nil {
			return nil, fmt.Errorf("on'yomi guess time: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list on'yomi guesses: %w", err)
	}
	return out, nil
}
