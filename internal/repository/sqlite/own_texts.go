package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.OwnTextStore = (*Store)(nil)

func (s *Store) SaveOwnText(ctx context.Context, userID int64, t domain.OwnText) (int64, bool, error) {
	var id int64
	// One statement counts and inserts, so two saves at once cannot pass the limit.
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO own_texts(user_id, title, sentences, meanings, by_ai, known_pct, created_at)
		 SELECT ?,?,?,?,?,?,? WHERE (SELECT COUNT(*) FROM own_texts WHERE user_id=?) < ?
		 RETURNING id`,
		userID, t.Title, strings.Join(t.Sentences, "\n"), strings.Join(t.Meanings, "\n"), t.ByAI, t.KnownPct, formatTime(t.Created),
		userID, domain.OwnTextLimit).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("sqlite: save own text: %w", err)
	}
	return id, true, nil
}

func (s *Store) OwnTexts(ctx context.Context, userID int64) ([]domain.OwnText, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, title, sentences, meanings, by_ai, known_pct, created_at FROM own_texts WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list own texts: %w", err)
	}
	defer rows.Close()
	var out []domain.OwnText
	for rows.Next() {
		var t domain.OwnText
		var sentences, meanings, created string
		if err := rows.Scan(&t.ID, &t.Title, &sentences, &meanings, &t.ByAI, &t.KnownPct, &created); err != nil {
			return nil, fmt.Errorf("sqlite: scan own text: %w", err)
		}
		t.Sentences = strings.Split(sentences, "\n")
		if meanings != "" {
			t.Meanings = strings.Split(meanings, "\n")
		}
		if t.Created, err = parseTime(created); err != nil {
			return nil, fmt.Errorf("sqlite: own text time: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list own texts: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteOwnText(ctx context.Context, userID, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM own_texts WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete own text: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: delete own text: %w", err)
	}
	return n > 0, nil
}
