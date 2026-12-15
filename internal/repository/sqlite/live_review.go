package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.LiveReviewStore = (*Store)(nil)

func (s *Store) SaveLiveItems(ctx context.Context, userID, id int64, items []domain.LiveItem) error {
	raw, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("sqlite: encode live items: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE live_sessions SET items=? WHERE id=? AND user_id=?`, string(raw), id, userID); err != nil {
		return fmt.Errorf("sqlite: save live items: %w", err)
	}
	return nil
}

func (s *Store) LiveReviewSession(ctx context.Context, userID, id int64) (domain.LiveReviewSession, bool, error) {
	var (
		started, items, transcript string
		review, applied            sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT started_at, items, transcript, review, applied_at FROM live_sessions WHERE id=? AND user_id=?`,
		id, userID).Scan(&started, &items, &transcript, &review, &applied)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.LiveReviewSession{}, false, nil
	}
	if err != nil {
		return domain.LiveReviewSession{}, false, fmt.Errorf("sqlite: load live review session: %w", err)
	}
	out := domain.LiveReviewSession{Applied: applied.Valid}
	if out.StartedAt, err = parseTime(started); err != nil {
		return domain.LiveReviewSession{}, false, fmt.Errorf("sqlite: live session %d started_at: %w", id, err)
	}
	if err := json.Unmarshal([]byte(items), &out.Items); err != nil {
		return domain.LiveReviewSession{}, false, fmt.Errorf("sqlite: live session %d items: %w", id, err)
	}
	if err := json.Unmarshal([]byte(transcript), &out.Turns); err != nil {
		return domain.LiveReviewSession{}, false, fmt.Errorf("sqlite: live session %d transcript: %w", id, err)
	}
	if review.Valid {
		var r domain.LiveReview
		if err := json.Unmarshal([]byte(review.String), &r); err != nil {
			return domain.LiveReviewSession{}, false, fmt.Errorf("sqlite: live session %d review: %w", id, err)
		}
		out.Review = &r
	}
	return out, true, nil
}

// SaveLiveReview keeps the first review, so two racing requests cannot judge
// one conversation twice.
func (s *Store) SaveLiveReview(ctx context.Context, userID, id int64, review domain.LiveReview) (bool, error) {
	raw, err := json.Marshal(review)
	if err != nil {
		return false, fmt.Errorf("sqlite: encode live review: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE live_sessions SET review=? WHERE id=? AND user_id=? AND review IS NULL`, string(raw), id, userID)
	if err != nil {
		return false, fmt.Errorf("sqlite: save live review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: save live review rows: %w", err)
	}
	return n == 1, nil
}

func (s *Store) ApplyLiveReview(ctx context.Context, userID, id int64, review domain.LiveReview, at time.Time) (bool, error) {
	raw, err := json.Marshal(review)
	if err != nil {
		return false, fmt.Errorf("sqlite: encode live review: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE live_sessions SET review=?, applied_at=? WHERE id=? AND user_id=? AND review IS NOT NULL AND applied_at IS NULL`,
		string(raw), formatTime(at), id, userID)
	if err != nil {
		return false, fmt.Errorf("sqlite: apply live review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: apply live review rows: %w", err)
	}
	return n == 1, nil
}
