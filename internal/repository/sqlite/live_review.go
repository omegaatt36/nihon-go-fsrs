package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

var _ live.ReviewStore = (*Store)(nil)

type storedLiveReview struct {
	Items       []live.ReviewItem      `json:"items"`
	Corrections []storedLiveCorrection `json:"corrections,omitempty"`
}

type storedLiveCorrection struct {
	Said    string `json:"said"`
	Target  string `json:"ja"`
	Meaning string `json:"zh"`
	Note    string `json:"note"`
}

func encodeLiveReview(review live.Review) ([]byte, error) {
	stored := storedLiveReview{Items: review.Items}
	for _, c := range review.Corrections {
		stored.Corrections = append(stored.Corrections, storedLiveCorrection{Said: c.Said, Target: c.Target, Meaning: c.Meaning, Note: c.Note})
	}
	return json.Marshal(stored)
}

func decodeLiveReview(raw string) (*live.Review, error) {
	var stored storedLiveReview
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, err
	}
	review := &live.Review{Items: stored.Items}
	for _, c := range stored.Corrections {
		review.Corrections = append(review.Corrections, learner.Correction{Said: c.Said, Target: c.Target, Meaning: c.Meaning, Note: c.Note})
	}
	return review, nil
}

func (s *Store) SaveLiveItems(ctx context.Context, userID, id int64, items []live.Item) error {
	raw, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("sqlite: encode live items: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE live_sessions SET items=? WHERE id=? AND user_id=?`, string(raw), id, userID); err != nil {
		return fmt.Errorf("sqlite: save live items: %w", err)
	}
	return nil
}

func (s *Store) LiveReviewSession(ctx context.Context, userID, id int64) (live.ReviewSession, bool, error) {
	var (
		started, items, transcript string
		review, applied            sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT started_at, items, transcript, review, applied_at FROM live_sessions WHERE id=? AND user_id=?`,
		id, userID).Scan(&started, &items, &transcript, &review, &applied)
	if errors.Is(err, sql.ErrNoRows) {
		return live.ReviewSession{}, false, nil
	}
	if err != nil {
		return live.ReviewSession{}, false, fmt.Errorf("sqlite: load live review session: %w", err)
	}
	out := live.ReviewSession{Applied: applied.Valid}
	if out.StartedAt, err = ParseTime(started); err != nil {
		return live.ReviewSession{}, false, fmt.Errorf("sqlite: live session %d started_at: %w", id, err)
	}
	if err := json.Unmarshal([]byte(items), &out.Items); err != nil {
		return live.ReviewSession{}, false, fmt.Errorf("sqlite: live session %d items: %w", id, err)
	}
	if err := json.Unmarshal([]byte(transcript), &out.Turns); err != nil {
		return live.ReviewSession{}, false, fmt.Errorf("sqlite: live session %d transcript: %w", id, err)
	}
	if review.Valid {
		if out.Review, err = decodeLiveReview(review.String); err != nil {
			return live.ReviewSession{}, false, fmt.Errorf("sqlite: live session %d review: %w", id, err)
		}
	}
	return out, true, nil
}

func (s *Store) SaveLiveReview(ctx context.Context, userID, id int64, review live.Review) (bool, error) {
	raw, err := encodeLiveReview(review)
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

func (s *Store) ApplyLiveReview(ctx context.Context, userID, id int64, review live.Review, at time.Time) (bool, error) {
	raw, err := encodeLiveReview(review)
	if err != nil {
		return false, fmt.Errorf("sqlite: encode live review: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE live_sessions SET review=?, applied_at=? WHERE id=? AND user_id=? AND review IS NOT NULL AND applied_at IS NULL`,
		string(raw), FormatTime(at), id, userID)
	if err != nil {
		return false, fmt.Errorf("sqlite: apply live review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: apply live review rows: %w", err)
	}
	return n == 1, nil
}
