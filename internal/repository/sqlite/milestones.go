package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.MilestoneStore = (*Store)(nil)

// backfillMilestone marks a learner whose progress predates milestones; see
// migration_milestones.sql.
const backfillMilestone = "backfill"

func (s *Store) ReachMilestones(ctx context.Context, userID int64, ids []string, at time.Time) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: begin milestones: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `DELETE FROM milestones WHERE user_id=? AND milestone=?`, userID, backfillMilestone)
	if err != nil {
		return nil, fmt.Errorf("sqlite: read milestone backfill: %w", err)
	}
	backfilled, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("sqlite: read milestone backfill: %w", err)
	}
	reachedAt := any(formatTime(at))
	if backfilled > 0 {
		reachedAt = nil
	}
	var reached []string
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, `INSERT INTO milestones(user_id, milestone, reached_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, userID, id, reachedAt)
		if err != nil {
			return nil, fmt.Errorf("sqlite: save milestone: %w", err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("sqlite: save milestone: %w", err)
		}
		if n > 0 && backfilled == 0 {
			reached = append(reached, id)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("sqlite: commit milestones: %w", err)
	}
	return reached, nil
}

func (s *Store) Milestones(ctx context.Context, userID int64) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT milestone, reached_at FROM milestones WHERE user_id=? AND milestone<>?`, userID, backfillMilestone)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list milestones: %w", err)
	}
	defer rows.Close()
	out := make(map[string]time.Time)
	for rows.Next() {
		var id string
		var reachedAt sql.NullString
		if err := rows.Scan(&id, &reachedAt); err != nil {
			return nil, fmt.Errorf("sqlite: scan milestone: %w", err)
		}
		var at time.Time
		if reachedAt.Valid {
			if at, err = parseTime(reachedAt.String); err != nil {
				return nil, fmt.Errorf("sqlite: milestone time %q: %w", reachedAt.String, err)
			}
		}
		out[id] = at
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: read milestones: %w", err)
	}
	return out, nil
}
