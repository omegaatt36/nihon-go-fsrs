package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

var _ domain.MilestoneStore = (*Store)(nil)

// backfillMilestone marks a learner whose progress predates milestones; see
// migrations/0032_milestones.sql.
const backfillMilestone = "backfill"

func (s *Store) ReachMilestones(ctx context.Context, userID int64, ids []string, at time.Time) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: begin milestones: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)
	backfilled, err := q.DeleteMilestone(ctx, sqlitedb.DeleteMilestoneParams{UserID: userID, Milestone: backfillMilestone})
	if err != nil {
		return nil, fmt.Errorf("sqlite: read milestone backfill: %w", err)
	}
	reachedAt := sql.NullString{String: formatTime(at), Valid: backfilled == 0}
	var reached []string
	for _, id := range ids {
		n, err := q.InsertMilestone(ctx, sqlitedb.InsertMilestoneParams{UserID: userID, Milestone: id, ReachedAt: reachedAt})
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
	rows, err := s.queries.ListMilestones(ctx, sqlitedb.ListMilestonesParams{UserID: userID, Milestone: backfillMilestone})
	if err != nil {
		return nil, fmt.Errorf("sqlite: list milestones: %w", err)
	}
	out := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		var at time.Time
		if row.ReachedAt.Valid {
			if at, err = parseTime(row.ReachedAt.String); err != nil {
				return nil, fmt.Errorf("sqlite: milestone time %q: %w", row.ReachedAt.String, err)
			}
		}
		out[row.Milestone] = at
	}
	return out, nil
}
