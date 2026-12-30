package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite/sqlitedb"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// why: RFC3339 in UTC makes lexicographic string order equal time order in SQL, with no SQLite datetime() conversion
const timeLayout = time.RFC3339

// FormatTime writes a time the way every table stores it.
func FormatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// ParseTime reads what FormatTime wrote.
func ParseTime(s string) (time.Time, error) {
	return time.Parse(timeLayout, s)
}

var (
	_ study.SchedulerStore  = (*Store)(nil)
	_ study.DailyPlanStore  = (*Store)(nil)
	_ study.MarkStore       = (*Store)(nil)
	_ study.AnswerHistory   = (*Store)(nil)
	_ study.AnswerRecorder  = (*Store)(nil)
	_ study.ProgressReports = (*Store)(nil)
)

func rowToProgress(row sqlitedb.Progress) (study.Progress, error) {
	dueAt, err := ParseTime(row.DueAt)
	if err != nil {
		return study.Progress{}, fmt.Errorf("sqlite: parse due_at %q: %w", row.DueAt, err)
	}
	lastSeen, err := ParseTime(row.LastSeen)
	if err != nil {
		return study.Progress{}, fmt.Errorf("sqlite: parse last_seen %q: %w", row.LastSeen, err)
	}
	return study.Progress{
		UserID:         row.UserID,
		ItemKind:       study.ItemKind(row.ItemKind),
		ItemKey:        row.ItemKey,
		Direction:      row.Direction,
		State:          fsrs.State(row.State),
		Stability:      row.Stability,
		Difficulty:     row.Difficulty,
		RemainingSteps: int(row.RemainingSteps),
		DueAt:          dueAt,
		Correct:        int(row.Correct),
		Wrong:          int(row.Wrong),
		LastSeen:       lastSeen,
	}, nil
}

func upsertParams(p study.Progress) sqlitedb.UpsertProgressParams {
	return sqlitedb.UpsertProgressParams{
		UserID:         p.UserID,
		ItemKind:       string(p.ItemKind),
		ItemKey:        p.ItemKey,
		Direction:      p.Direction,
		State:          int64(p.State),
		Stability:      p.Stability,
		Difficulty:     p.Difficulty,
		RemainingSteps: int64(p.RemainingSteps),
		DueAt:          FormatTime(p.DueAt),
		Correct:        int64(p.Correct),
		Wrong:          int64(p.Wrong),
		LastSeen:       FormatTime(p.LastSeen),
	}
}

func (s *Store) Get(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string) (study.Progress, bool, error) {
	p, ok, err := getProgress(ctx, s.queries, userID, kind, direction, itemKey)
	if err != nil || !ok {
		return study.Progress{}, false, err
	}
	if p.RestedUntil, err = loadRest(ctx, s.db, p); err != nil {
		return study.Progress{}, false, err
	}
	return p, true, nil
}

func getProgress(ctx context.Context, queries *sqlitedb.Queries, userID int64, kind study.ItemKind, direction, itemKey string) (study.Progress, bool, error) {
	row, err := queries.GetProgress(ctx, sqlitedb.GetProgressParams{
		UserID:    userID,
		ItemKind:  string(kind),
		ItemKey:   itemKey,
		Direction: direction,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return study.Progress{}, false, nil
	}
	if err != nil {
		return study.Progress{}, false, fmt.Errorf("sqlite: get progress: %w", err)
	}
	p, err := rowToProgress(row)
	if err != nil {
		return study.Progress{}, false, err
	}
	return p, true, nil
}

func (s *Store) Upsert(ctx context.Context, p study.Progress) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin upsert progress: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.queries.WithTx(tx).UpsertProgress(ctx, upsertParams(p)); err != nil {
		return fmt.Errorf("sqlite: upsert progress: %w", err)
	}
	if err := saveRest(ctx, tx, p); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit upsert progress: %w", err)
	}
	return nil
}

func (s *Store) Due(ctx context.Context, userID int64, kind study.ItemKind, direction string, now time.Time, limit int) ([]study.Progress, error) {
	rows, err := s.queries.DueItems(ctx, sqlitedb.DueItemsParams{
		UserID:    userID,
		ItemKind:  string(kind),
		Direction: direction,
		DueAt:     FormatTime(now),
		Limit:     int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: due items: %w", err)
	}
	out := make([]study.Progress, 0, len(rows))
	for _, row := range rows {
		p, err := rowToProgress(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) SeenKeys(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	keys, err := s.queries.SeenItemKeys(ctx, sqlitedb.SeenItemKeysParams{
		UserID:    userID,
		ItemKind:  string(kind),
		Direction: direction,
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: seen item keys: %w", err)
	}
	out := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		out[k] = struct{}{}
	}
	return out, nil
}

func (s *Store) LearnedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	keys, err := s.queries.LearnedItemKeys(ctx, sqlitedb.LearnedItemKeysParams{UserID: userID, ItemKind: string(kind)})
	if err != nil {
		return nil, fmt.Errorf("sqlite: learned item keys: %w", err)
	}
	out := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		out[k] = struct{}{}
	}
	return out, nil
}

func (s *Store) LearnedKeysIn(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	keys, err := s.queries.LearnedItemKeysIn(ctx, sqlitedb.LearnedItemKeysInParams{UserID: userID, ItemKind: string(kind), Direction: direction})
	if err != nil {
		return nil, fmt.Errorf("sqlite: learned item keys in %s: %w", direction, err)
	}
	out := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		out[k] = struct{}{}
	}
	return out, nil
}

func (s *Store) kindProgress(ctx context.Context, userID int64, kind study.ItemKind) ([]study.Progress, error) {
	rows, err := s.queries.KindProgressRows(ctx, sqlitedb.KindProgressRowsParams{UserID: userID, ItemKind: string(kind)})
	if err != nil {
		return nil, fmt.Errorf("sqlite: kind progress rows: %w", err)
	}
	out := make([]study.Progress, 0, len(rows))
	for _, row := range rows {
		p, err := rowToProgress(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) RetrievabilityFor(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (map[string]float64, error) {
	rows, err := s.kindProgress(ctx, userID, kind)
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(rows))
	for _, p := range rows {
		r := p.Retrievability(now)
		if best, seen := out[p.ItemKey]; !seen || r > best {
			out[p.ItemKey] = r
		}
	}
	return out, nil
}

func (s *Store) ItemProgress(ctx context.Context, userID int64, kind study.ItemKind, itemKey string) ([]study.Progress, error) {
	rows, err := s.queries.ItemProgressRows(ctx, sqlitedb.ItemProgressRowsParams{
		UserID:   userID,
		ItemKind: string(kind),
		ItemKey:  itemKey,
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: item progress: %w", err)
	}
	out := make([]study.Progress, 0, len(rows))
	for _, row := range rows {
		p, err := rowToProgress(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

const recentWindow = 7 * 24 * time.Hour

func (s *Store) Stats(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (study.ProgressStats, error) {
	var stats study.ProgressStats

	rows, err := s.kindProgress(ctx, userID, kind)
	if err != nil {
		return stats, err
	}
	weakest := make(map[string]float64, len(rows))
	for _, p := range rows {
		r := p.Retrievability(now)
		if lowest, seen := weakest[p.ItemKey]; !seen || r < lowest {
			weakest[p.ItemKey] = r
		}
	}
	for _, r := range weakest {
		stats.Retention[study.RetentionBand(r)]++
	}

	totals, err := s.queries.Totals(ctx, sqlitedb.TotalsParams{UserID: userID, ItemKind: string(kind)})
	if err != nil {
		return stats, fmt.Errorf("sqlite: totals: %w", err)
	}
	stats.TotalCorrect = int(toInt64(totals.TotalCorrect))
	stats.TotalWrong = int(toInt64(totals.TotalWrong))

	recent, err := s.queries.RecentlySeenCount(ctx, sqlitedb.RecentlySeenCountParams{
		UserID:   userID,
		ItemKind: string(kind),
		LastSeen: FormatTime(now.Add(-recentWindow)),
	})
	if err != nil {
		return stats, fmt.Errorf("sqlite: recently seen count: %w", err)
	}
	stats.Last7Days = int(recent)

	return stats, nil
}

func toInt64(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	default:
		return 0
	}
}

// why: the modernc driver may return TEXT aggregates as []byte; without this case they stringify as byte arrays
func toStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}

func rowToMostMissedProgress(userID int64, kind study.ItemKind, row sqlitedb.MostMissedRow) (study.Progress, error) {
	dueAt, err := ParseTime(toStr(row.DueAt))
	if err != nil {
		return study.Progress{}, fmt.Errorf("sqlite: parse due_at %v: %w", row.DueAt, err)
	}
	lastSeen, err := ParseTime(toStr(row.LastSeen))
	if err != nil {
		return study.Progress{}, fmt.Errorf("sqlite: parse last_seen %v: %w", row.LastSeen, err)
	}
	return study.Progress{
		UserID:    userID,
		ItemKind:  kind,
		ItemKey:   row.ItemKey,
		Direction: row.WorstDirection,
		DueAt:     dueAt,
		Correct:   int(toInt64(row.Correct)),
		Wrong:     int(toInt64(row.Wrong)),
		LastSeen:  lastSeen,
	}, nil
}

func (s *Store) MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error) {
	rows, err := s.queries.MostMissed(ctx, sqlitedb.MostMissedParams{
		UserID:   userID,
		ItemKind: string(kind),
		Limit:    int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: most missed: %w", err)
	}
	out := make([]study.Progress, 0, len(rows))
	for _, row := range rows {
		p, err := rowToMostMissedProgress(userID, kind, row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) KnownUsers(ctx context.Context) ([]int64, error) {
	users, err := s.queries.KnownUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: known users: %w", err)
	}
	return users, nil
}

func (s *Store) DueAcrossKinds(ctx context.Context, userID int64, now time.Time, limit int) ([]study.Progress, error) {
	rows, err := s.queries.DueItemsAcrossKinds(ctx, sqlitedb.DueItemsAcrossKindsParams{
		UserID: userID,
		DueAt:  FormatTime(now),
		Limit:  int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: due items across kinds: %w", err)
	}
	out := make([]study.Progress, 0, len(rows))
	for _, row := range rows {
		p, err := rowToProgress(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) TouchedSince(ctx context.Context, userID int64, since time.Time) ([]study.Progress, error) {
	rows, err := s.queries.ProgressTouchedSince(ctx, sqlitedb.ProgressTouchedSinceParams{
		UserID:   userID,
		LastSeen: FormatTime(since),
	})
	if err != nil {
		return nil, fmt.Errorf("sqlite: progress touched since: %w", err)
	}
	out := make([]study.Progress, 0, len(rows))
	for _, row := range rows {
		p, err := rowToProgress(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

var guestTables = []string{
	"ai_usage",
	"answer_history",
	"answer_mistakes",
	"answer_receipts",
	"card_rests",
	"corrections",
	"daily_activity",
	"daily_plan_extras",
	"daily_plan_introductions",
	"daily_plan_settings",
	"learner_preferences",
	"lesson_checks",
	"live_sessions",
	"milestones",
	"onyomi_guesses",
	"reminder_dedup",
	"reminder_settings",
	"word_mark",
	"word_mnemonics",
}

func (s *Store) DeleteGuestProgressBefore(ctx context.Context, before time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin guest purge: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := s.queries.WithTx(tx).DeleteGuestProgressBefore(ctx, FormatTime(before)); err != nil {
		return fmt.Errorf("sqlite: delete guest progress before: %w", err)
	}
	for _, table := range guestTables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id < 0 AND user_id NOT IN (SELECT user_id FROM progress) AND user_id NOT IN (SELECT user_id FROM sessions)`); err != nil {
			return fmt.Errorf("sqlite: delete guest %s: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit guest purge: %w", err)
	}
	return nil
}

// ClearOnReset makes ResetKind also delete what the learner has in table, which needs a
// user_id column. Call it before the store is used.
func (s *Store) ClearOnReset(kind study.ItemKind, table string) {
	if s.clearedWith == nil {
		s.clearedWith = map[study.ItemKind][]string{}
	}
	s.clearedWith[kind] = append(s.clearedWith[kind], table)
}

func (s *Store) ResetKind(ctx context.Context, userID int64, kind study.ItemKind) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin reset %s: %w", kind, err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"progress", "daily_plan_introductions", "answer_history", "answer_mistakes", "card_rests"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id=? AND item_kind=?`, userID, string(kind)); err != nil {
			return fmt.Errorf("sqlite: reset %s in %s: %w", kind, table, err)
		}
	}
	for _, table := range s.clearedWith[kind] {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id=?`, userID); err != nil {
			return fmt.Errorf("sqlite: reset %s in %s: %w", kind, table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit reset %s: %w", kind, err)
	}
	return nil
}

func (s *Store) Mark(ctx context.Context, userID int64, itemKey, mark string) error {
	if err := s.queries.UpsertWordMark(ctx, sqlitedb.UpsertWordMarkParams{
		UserID:  userID,
		ItemKey: itemKey,
		Mark:    mark,
	}); err != nil {
		return fmt.Errorf("sqlite: upsert word mark: %w", err)
	}
	return nil
}

func (s *Store) Unmark(ctx context.Context, userID int64, itemKey string) error {
	if err := s.queries.DeleteWordMark(ctx, sqlitedb.DeleteWordMarkParams{
		UserID:  userID,
		ItemKey: itemKey,
	}); err != nil {
		return fmt.Errorf("sqlite: delete word mark: %w", err)
	}
	return nil
}

func (s *Store) MarksFor(ctx context.Context, userID int64) (map[string]string, error) {
	rows, err := s.queries.WordMarksForUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: word marks for user: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.ItemKey] = row.Mark
	}
	return out, nil
}

func (s *Store) ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []study.Progress) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin mark apply: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)
	if err := q.UpsertWordMark(ctx, sqlitedb.UpsertWordMarkParams{
		UserID:  userID,
		ItemKey: itemKey,
		Mark:    mark,
	}); err != nil {
		return fmt.Errorf("sqlite: upsert word mark: %w", err)
	}
	for _, p := range resets {
		p.UserID = userID
		if err := q.UpsertProgress(ctx, upsertParams(p)); err != nil {
			return fmt.Errorf("sqlite: upsert progress reset: %w", err)
		}
		if err := saveRest(ctx, tx, p); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit mark apply: %w", err)
	}
	return nil
}
