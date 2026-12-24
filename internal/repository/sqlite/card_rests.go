package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

var _ study.RestStore = (*Store)(nil)

func (s *Store) MissesSince(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string, since time.Time) ([]time.Time, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT answered_at FROM answer_history
		 WHERE user_id=? AND item_kind=? AND item_key=? AND direction=? AND correct=0 AND answered_at>?`,
		userID, string(kind), itemKey, direction, formatTime(since))
	if err != nil {
		return nil, fmt.Errorf("sqlite: query misses: %w", err)
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var answered string
		if err := rows.Scan(&answered); err != nil {
			return nil, fmt.Errorf("sqlite: scan miss: %w", err)
		}
		at, err := parseTime(answered)
		if err != nil {
			return nil, fmt.Errorf("sqlite: parse answer time %q: %w", answered, err)
		}
		out = append(out, at)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: read misses: %w", err)
	}
	return out, nil
}

func (s *Store) RestingCards(ctx context.Context, userID int64, now time.Time) ([]study.Progress, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.item_kind, p.item_key, p.direction, p.state, p.stability, p.difficulty, p.remaining_steps,
		        p.due_at, p.correct, p.wrong, p.last_seen, r.rested_until
		 FROM card_rests r
		 JOIN progress p USING (user_id, item_kind, item_key, direction)
		 WHERE r.user_id=? AND r.rested_until>?
		 ORDER BY r.rested_until, p.item_kind, p.item_key, p.direction`,
		userID, formatTime(now))
	if err != nil {
		return nil, fmt.Errorf("sqlite: query resting cards: %w", err)
	}
	defer rows.Close()
	var out []study.Progress
	for rows.Next() {
		row := sqlitedb.Progress{UserID: userID}
		var until string
		if err := rows.Scan(&row.ItemKind, &row.ItemKey, &row.Direction, &row.State, &row.Stability, &row.Difficulty, &row.RemainingSteps,
			&row.DueAt, &row.Correct, &row.Wrong, &row.LastSeen, &until); err != nil {
			return nil, fmt.Errorf("sqlite: scan resting card: %w", err)
		}
		p, err := rowToProgress(row)
		if err != nil {
			return nil, err
		}
		if p.RestedUntil, err = parseTime(until); err != nil {
			return nil, fmt.Errorf("sqlite: parse rested_until %q: %w", until, err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: read resting cards: %w", err)
	}
	return out, nil
}

func (s *Store) EndRest(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("sqlite: begin end of rest: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	at := formatTime(now)
	result, err := tx.ExecContext(ctx,
		`UPDATE card_rests SET rested_until=? WHERE user_id=? AND item_kind=? AND item_key=? AND direction=? AND rested_until>?`,
		at, userID, string(kind), itemKey, direction, at)
	if err != nil {
		return false, fmt.Errorf("sqlite: end rest: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: end rest: %w", err)
	}
	if count == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE progress SET due_at=? WHERE user_id=? AND item_kind=? AND item_key=? AND direction=?`,
		at, userID, string(kind), itemKey, direction); err != nil {
		return false, fmt.Errorf("sqlite: make rested card due: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("sqlite: commit end of rest: %w", err)
	}
	return true, nil
}

func loadRest(ctx context.Context, db *sql.DB, p study.Progress) (time.Time, error) {
	var until string
	err := db.QueryRowContext(ctx,
		`SELECT rested_until FROM card_rests WHERE user_id=? AND item_kind=? AND item_key=? AND direction=?`,
		p.UserID, string(p.ItemKind), p.ItemKey, p.Direction).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("sqlite: read rest: %w", err)
	}
	at, err := parseTime(until)
	if err != nil {
		return time.Time{}, fmt.Errorf("sqlite: parse rested_until %q: %w", until, err)
	}
	return at, nil
}

func saveRest(ctx context.Context, tx *sql.Tx, p study.Progress) error {
	if p.RestedUntil.IsZero() {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO card_rests(user_id, item_kind, item_key, direction, rested_until) VALUES(?,?,?,?,?)
		 ON CONFLICT (user_id, item_kind, item_key, direction) DO UPDATE SET rested_until=excluded.rested_until`,
		p.UserID, string(p.ItemKind), p.ItemKey, p.Direction, formatTime(p.RestedUntil)); err != nil {
		return fmt.Errorf("sqlite: save rest: %w", err)
	}
	return nil
}
