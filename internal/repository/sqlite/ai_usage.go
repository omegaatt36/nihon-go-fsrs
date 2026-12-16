package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.AIUsageStore = (*Store)(nil)

// ReserveAIUse counts one call in a single statement, so two concurrent
// requests cannot both take the last slot.
func (s *Store) ReserveAIUse(ctx context.Context, userID int64, feature domain.AIFeature, day string, limit int) (bool, error) {
	if limit <= 0 {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO ai_usage(user_id, feature, day, count) VALUES(?,?,?,1)
		 ON CONFLICT(user_id, feature, day) DO UPDATE SET count = count + 1 WHERE count < ?`,
		userID, string(feature), day, limit)
	if err != nil {
		return false, fmt.Errorf("sqlite: reserve ai use: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: reserve ai use rows: %w", err)
	}
	return n == 1, nil
}

func (s *Store) ReleaseAIUse(ctx context.Context, userID int64, feature domain.AIFeature, day string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE ai_usage SET count = count - 1 WHERE user_id=? AND feature=? AND day=? AND count > 0`,
		userID, string(feature), day); err != nil {
		return fmt.Errorf("sqlite: release ai use: %w", err)
	}
	return nil
}

func (s *Store) AIUses(ctx context.Context, userID int64, feature domain.AIFeature, day string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT count FROM ai_usage WHERE user_id=? AND feature=? AND day=?`,
		userID, string(feature), day).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("sqlite: count ai use: %w", err)
	}
	return n, nil
}
