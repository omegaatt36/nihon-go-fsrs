package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const defaultDailyNewLimit = 5

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, error) {
	return dailyPlan(ctx, s.db, userID, now)
}

func dailyPlan(ctx context.Context, q queryer, userID int64, now time.Time) (study.DailyPlan, error) {
	p, _, err := dailyPlanOn(ctx, q, userID, now)
	return p, err
}

func dailyPlanOn(ctx context.Context, q queryer, userID int64, now time.Time) (study.DailyPlan, string, error) {
	p := defaultDailyPlan()
	err := q.QueryRowContext(ctx, `SELECT new_limit, timezone FROM daily_plan_settings WHERE user_id=?`, userID).Scan(&p.NewLimit, &p.Timezone)
	switch {
	case err == nil:
		p.Saved = true
	case !errors.Is(err, sql.ErrNoRows):
		return p, "", err
	}
	loc, err := domain.ParseTimezone(p.Timezone)
	if err != nil {
		return p, "", err
	}
	day := now.In(loc).Format(time.DateOnly)
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM daily_plan_introductions WHERE user_id=? AND day=?`, userID, day).Scan(&p.Introduced); err != nil {
		return p, "", err
	}
	if err := q.QueryRowContext(ctx, `SELECT extra FROM daily_plan_extras WHERE user_id=? AND day=?`, userID, day).Scan(&p.ExtraToday); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, "", err
	}
	return p, day, nil
}

func defaultDailyPlan() study.DailyPlan {
	return study.DailyPlan{NewLimit: defaultDailyNewLimit, Timezone: domain.DefaultTimezone()}
}

func (s *Store) SaveDailyPlan(ctx context.Context, userID int64, p study.DailyPlan) error {
	if p.NewLimit < 0 || p.NewLimit > 100 {
		return fmt.Errorf("invalid daily plan")
	}
	if _, err := domain.ParseTimezone(p.Timezone); err != nil {
		return fmt.Errorf("invalid daily plan: %w", err)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO daily_plan_settings(user_id,new_limit,timezone) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET new_limit=excluded.new_limit,timezone=excluded.timezone`, userID, p.NewLimit, p.Timezone)
	return err
}

func (s *Store) AllowMoreToday(ctx context.Context, userID int64, count int, now time.Time) error {
	if count <= 0 {
		return fmt.Errorf("sqlite: allow %d more new items", count)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin allow more new items: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	p, day, err := dailyPlanOn(ctx, tx, userID, now)
	if err != nil {
		return fmt.Errorf("sqlite: load daily plan: %w", err)
	}
	if !p.Spent() {
		return nil
	}
	extra := p.Introduced + count - p.NewLimit
	if _, err := tx.ExecContext(ctx, `INSERT INTO daily_plan_extras(user_id,day,extra) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET day=excluded.day,extra=excluded.extra`, userID, day, extra); err != nil {
		return fmt.Errorf("sqlite: save extra new items: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit extra new items: %w", err)
	}
	return nil
}

func (s *Store) InitializeDailyPlan(ctx context.Context, userID int64, timezone string) error {
	if _, err := domain.ParseTimezone(timezone); err != nil {
		return fmt.Errorf("invalid daily plan: %w", err)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO daily_plan_settings(user_id,new_limit,timezone) VALUES(?,?,?) ON CONFLICT(user_id) DO NOTHING`, userID, defaultDailyNewLimit, timezone)
	return err
}

func (s *Store) IntroduceItem(ctx context.Context, userID int64, kind study.ItemKind, key string, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var known int
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM progress WHERE user_id=? AND item_kind=? AND item_key=? UNION ALL SELECT 1 FROM daily_plan_introductions WHERE user_id=? AND item_kind=? AND item_key=?)`, userID, string(kind), key, userID, string(kind), key).Scan(&known); err != nil {
		return false, err
	}
	if known != 0 {
		return true, tx.Commit()
	}
	p, day, err := dailyPlanOn(ctx, tx, userID, now)
	if err != nil {
		return false, err
	}
	if p.Spent() {
		return false, nil
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO daily_plan_introductions(user_id,item_kind,item_key,day) VALUES(?,?,?,?)`, userID, string(kind), key, day); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Store) IntroducedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	return s.itemKeys(ctx, `SELECT item_key FROM progress WHERE user_id=? AND item_kind=? UNION SELECT item_key FROM daily_plan_introductions WHERE user_id=? AND item_kind=?`, userID, string(kind), userID, string(kind))
}

func (s *Store) IntroducedToday(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (map[string]struct{}, error) {
	_, day, err := dailyPlanOn(ctx, s.db, userID, now)
	if err != nil {
		return nil, fmt.Errorf("sqlite: load daily plan: %w", err)
	}
	return s.itemKeys(ctx, `SELECT item_key FROM daily_plan_introductions WHERE user_id=? AND item_kind=? AND day=?`, userID, string(kind), day)
}

func (s *Store) itemKeys(ctx context.Context, query string, args ...any) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]struct{})
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			return nil, err
		}
		result[key] = struct{}{}
	}
	return result, rows.Err()
}
