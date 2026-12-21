package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

var _ study.AnswerRecorder = (*Store)(nil)

// RecordAnswer stores the memory state and its corresponding answer together.
func (s *Store) RecordAnswer(ctx context.Context, prev, next study.Progress, correct bool, mode study.InputMode, isNew bool) error {
	return s.RecordAnswerOnce(ctx, prev, next, correct, mode, isNew, "", "")
}

// AnswerRecorded lets a retry after a lost response return the original result
// without advancing progress again. IDs are scoped to the signed-in user.
func (s *Store) AnswerRecorded(ctx context.Context, userID int64, requestID, fingerprint string) (bool, error) {
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT fingerprint FROM answer_receipts WHERE user_id=? AND request_id=?`, userID, requestID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("sqlite: read answer receipt: %w", err)
	}
	if stored != fingerprint {
		return false, study.ErrAnswerConflict
	}
	return true, nil
}

// The receipt and answer commit together, so a failed save stays retryable.
func (s *Store) RecordAnswerOnce(ctx context.Context, prev, next study.Progress, correct bool, mode study.InputMode, isNew bool, requestID, fingerprint string) error {
	return s.recordAnswer(ctx, prev, next, correct, mode, isNew, requestID, fingerprint, true)
}

// Extra practice is activity, but is not evidence of recall after a scheduled
// interval. Keep it in history without a previous_at or a progress update.
func (s *Store) RecordPractice(ctx context.Context, prev study.Progress, mode study.InputMode, now time.Time, requestID, fingerprint string) error {
	next := prev
	next.LastSeen = now
	return s.recordAnswer(ctx, prev, next, true, mode, false, requestID, fingerprint, false)
}

func (s *Store) recordAnswer(ctx context.Context, prev, next study.Progress, correct bool, mode study.InputMode, isNew bool, requestID, fingerprint string, scheduled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin answer: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if requestID != "" {
		result, err := tx.ExecContext(ctx, `INSERT INTO answer_receipts(user_id,request_id,fingerprint) VALUES(?,?,?) ON CONFLICT DO NOTHING`, next.UserID, requestID, fingerprint)
		if err != nil {
			return fmt.Errorf("sqlite: save answer receipt: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			var stored string
			if err := tx.QueryRowContext(ctx, `SELECT fingerprint FROM answer_receipts WHERE user_id=? AND request_id=?`, next.UserID, requestID).Scan(&stored); err != nil {
				return err
			}
			if stored != fingerprint {
				return study.ErrAnswerConflict
			}
			return nil
		}
	}
	queries := s.queries.WithTx(tx)
	current, found, err := getProgress(ctx, queries, next.UserID, next.ItemKind, next.Direction, next.ItemKey)
	if err != nil {
		return err
	}
	// Compare the stored representation because SQLite timestamps have second precision.
	if found == isNew || (found && upsertParams(current) != upsertParams(prev)) {
		return study.ErrStaleProgress
	}
	if scheduled {
		if err := queries.UpsertProgress(ctx, upsertParams(next)); err != nil {
			return fmt.Errorf("sqlite: save answer progress: %w", err)
		}
	}
	var previous any
	if scheduled && !isNew && !prev.LastSeen.IsZero() {
		previous = formatTime(prev.LastSeen)
		var exposure string
		err := tx.QueryRowContext(ctx, `SELECT answered_at FROM answer_history WHERE user_id=? AND item_kind=? AND item_key=? AND direction=? ORDER BY id DESC LIMIT 1`, next.UserID, string(next.ItemKind), next.ItemKey, next.Direction).Scan(&exposure)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("sqlite: read last exposure: %w", err)
		}
		if err == nil {
			previous = exposure
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO answer_history(user_id,item_kind,item_key,direction,answered_at,previous_at,correct,input_mode,is_new,state_after) VALUES(?,?,?,?,?,?,?,?,?,?)`, next.UserID, string(next.ItemKind), next.ItemKey, next.Direction, formatTime(next.LastSeen), previous, correct, int(mode), isNew, int(next.State))
	if err != nil {
		return fmt.Errorf("sqlite: save answer history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit answer: %w", err)
	}
	return nil
}

// AnswersSince returns every answer recorded at or after since, oldest first.
func (s *Store) AnswersSince(ctx context.Context, userID int64, since time.Time) ([]study.AnswerRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_kind,item_key,direction,answered_at,previous_at,correct,input_mode,is_new FROM answer_history WHERE user_id=? AND answered_at>=? ORDER BY answered_at,id`, userID, formatTime(since))
	if err != nil {
		return nil, fmt.Errorf("sqlite: query answer history: %w", err)
	}
	defer rows.Close()

	var out []study.AnswerRecord
	for rows.Next() {
		var kind, key, direction, answered string
		var previous sql.NullString
		var correct, inputMode, isNew int
		if err := rows.Scan(&kind, &key, &direction, &answered, &previous, &correct, &inputMode, &isNew); err != nil {
			return nil, fmt.Errorf("sqlite: scan answer history: %w", err)
		}
		at, err := parseTime(answered)
		if err != nil {
			return nil, fmt.Errorf("sqlite: parse answer time %q: %w", answered, err)
		}
		var previousAt time.Time
		if previous.Valid {
			if previousAt, err = parseTime(previous.String); err != nil {
				return nil, fmt.Errorf("sqlite: parse previous answer time %q: %w", previous.String, err)
			}
		}
		out = append(out, study.AnswerRecord{
			ItemKind:   study.ItemKind(kind),
			ItemKey:    key,
			Direction:  direction,
			AnsweredAt: at,
			Correct:    correct == 1,
			InputMode:  study.InputMode(inputMode),
			IsNew:      isNew == 1,
			PreviousAt: previousAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: read answer history: %w", err)
	}
	return out, nil
}

const (
	// recallWindow is how far back the delayed-recall counts look.
	recallWindow = 7 * 24 * time.Hour
	// retentionWindow is how far back the retention count looks.
	retentionWindow = 30 * 24 * time.Hour
)

// RecallReport counts the first eligible answer per item and direction over
// the last seven days, and every scheduled review over the last 30 days.
func (s *Store) RecallReport(ctx context.Context, userID int64, now time.Time) (study.RecallReport, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_kind,item_key,direction,answered_at,previous_at,correct,input_mode FROM answer_history WHERE user_id=? AND answered_at>=? AND answered_at<=? AND previous_at IS NOT NULL ORDER BY answered_at,id`, userID, formatTime(now.Add(-retentionWindow)), formatTime(now))
	if err != nil {
		return study.RecallReport{}, fmt.Errorf("sqlite: query recall report: %w", err)
	}
	defer rows.Close()
	var result study.RecallReport
	seenDay, seenThree := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var kind, key, direction, answered, previous string
		var correct bool
		var mode study.InputMode
		if err := rows.Scan(&kind, &key, &direction, &answered, &previous, &correct, &mode); err != nil {
			return result, fmt.Errorf("sqlite: scan recall report: %w", err)
		}
		at, err := time.Parse(time.RFC3339Nano, answered)
		if err != nil {
			return result, err
		}
		before, err := time.Parse(time.RFC3339Nano, previous)
		if err != nil {
			return result, err
		}
		result.Retention.Add(correct)
		if at.Before(now.Add(-recallWindow)) {
			continue
		}
		gap := at.Sub(before)
		identity := kind + "\x00" + key + "\x00" + direction
		unaided := mode != study.InputChoice
		if gap >= 24*time.Hour && gap < 48*time.Hour && !seenDay[identity] {
			seenDay[identity] = true
			result.NextDay.Add(correct)
			if unaided {
				result.UnaidedNextDay.Add(correct)
			}
		}
		if gap >= 72*time.Hour && !seenThree[identity] {
			seenThree[identity] = true
			result.ThreeDays.Add(correct)
			if unaided {
				result.UnaidedThreeDays.Add(correct)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("sqlite: read recall report: %w", err)
	}
	return result, nil
}
