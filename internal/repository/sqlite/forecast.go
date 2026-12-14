package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Forecast returns due-item counts for each of the next days learner-local
// calendar days starting with today. Overdue rows (due_at before today's
// local midnight) fold into today's bucket, zero-count days are present, and
// every item kind counts. now anchors "today" in its own location, matching
// the reminder bot's learner-local day semantics.
func (s *Store) Forecast(ctx context.Context, userID int64, now time.Time, days int) ([]domain.ForecastDay, error) {
	if days <= 0 {
		return []domain.ForecastDay{}, nil
	}

	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	// bounds[i] is the RFC3339 UTC instant of the learner-local midnight
	// that ends bucket i (and starts bucket i+1), so bucket i spans the
	// learner-local day today+i. Stored due_at values share formatTime's
	// fixed-width UTC layout, so lexicographic string comparison matches
	// instant comparison without any SQLite datetime conversion — the
	// same convention DueCount and friends use (see progress.go's
	// timeLayout comment).
	bounds := make([]string, days)
	for i := range bounds {
		bounds[i] = formatTime(today.AddDate(0, 0, i+1))
	}

	// One aggregate query buckets every row by day index through a
	// chain of string comparisons against the precomputed boundaries, so
	// counting happens entirely in SQL — no progress rows reach Go. The
	// CASE arity varies with days, which sqlc's fixed-shape generation
	// cannot express; this is the one deliberately hand-written query,
	// with every boundary bound as a parameter and the bucket indexes in
	// THEN literals coming from the loop counter, never user input. There
	// is deliberately no lower bound on due_at: rows older than today are
	// exactly the overdue set, and the first WHEN folds them into today's
	// bucket. The upper bound keeps rows inside (-inf,
	// bounds[days-1]), so every counted row matches some WHEN and the
	// CASE needs no ELSE.
	var q strings.Builder
	q.WriteString("SELECT CASE")
	for i := 0; i < days; i++ {
		fmt.Fprintf(&q, " WHEN due_at < ? THEN %d", i)
	}
	q.WriteString(" END AS bucket, COUNT(*) AS n FROM progress")
	q.WriteString(" WHERE user_id = ? AND due_at < ? GROUP BY bucket")

	args := make([]any, 0, days+2)
	for _, b := range bounds {
		args = append(args, b)
	}
	args = append(args, userID, bounds[days-1])

	rows, err := s.db.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: forecast counts: %w", err)
	}
	defer rows.Close()

	// Pre-fill every day, so zero-count days survive the GROUP BY's
	// absence of empty buckets.
	out := make([]domain.ForecastDay, days)
	for i := range out {
		out[i] = domain.ForecastDay{Date: formatDate(today.AddDate(0, 0, i))}
	}
	for rows.Next() {
		var bucket, n int64
		if err := rows.Scan(&bucket, &n); err != nil {
			return nil, fmt.Errorf("sqlite: scan forecast bucket: %w", err)
		}
		if bucket < 0 || bucket >= int64(days) {
			return nil, fmt.Errorf("sqlite: forecast bucket index %d out of range [0,%d)", bucket, days)
		}
		out[bucket].DueCount = int(n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate forecast buckets: %w", err)
	}
	return out, nil
}
