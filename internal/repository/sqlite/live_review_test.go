package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestLiveReviewIsJudgedAndAppliedOnce(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	start := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	id, err := s.StartLiveSession(ctx, 7, start, "live-model", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	items := []live.Item{{Key: "水\tみず", Text: "水（みず）", Meaning: "water"}}
	if err := s.SaveLiveItems(ctx, 7, id, items); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLiveItems(ctx, 8, id, nil); err != nil {
		t.Fatal(err)
	}
	turns := []live.Turn{{Role: "user", Text: "みず"}}
	if _, err := s.SaveLiveTranscript(ctx, 7, id, turns); err != nil {
		t.Fatal(err)
	}

	got, found, err := s.LiveReviewSession(ctx, 7, id)
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	if !got.StartedAt.Equal(start) || !reflect.DeepEqual(got.Items, items) || !reflect.DeepEqual(got.Turns, turns) || got.Review != nil || got.Applied {
		t.Errorf("session = %+v; another learner's write must not change the items", got)
	}
	if _, found, _ := s.LiveReviewSession(ctx, 8, id); found {
		t.Error("another learner can read the session")
	}

	first := live.Review{Items: []live.ReviewItem{{Item: items[0], Outcome: live.Correct, Direction: string(domain.WordMeaningReading), LearnerSaid: "みず"}}}
	second := live.Review{Items: []live.ReviewItem{{Item: items[0], Outcome: live.Wrong}}}
	if saved, err := s.SaveLiveReview(ctx, 7, id, first); err != nil || !saved {
		t.Fatalf("first review: saved %v, err %v", saved, err)
	}
	if saved, err := s.SaveLiveReview(ctx, 7, id, second); err != nil || saved {
		t.Errorf("second review: saved %v, err %v; want the first to stand", saved, err)
	}

	applied := first
	applied.Items = slices.Clone(first.Items)
	applied.Items[0].Applied = true
	if ok, err := s.ApplyLiveReview(ctx, 8, id, applied, start); err != nil || ok {
		t.Errorf("another learner applied: ok %v, err %v", ok, err)
	}
	if ok, err := s.ApplyLiveReview(ctx, 7, id, applied, start); err != nil || !ok {
		t.Fatalf("apply: ok %v, err %v", ok, err)
	}
	if ok, err := s.ApplyLiveReview(ctx, 7, id, applied, start); err != nil || ok {
		t.Errorf("second apply: ok %v, err %v; want refused", ok, err)
	}
	got, _, _ = s.LiveReviewSession(ctx, 7, id)
	if !got.Applied || got.Review == nil || !reflect.DeepEqual(*got.Review, applied) {
		t.Errorf("after apply = %+v", got)
	}
}

func TestLiveReviewReadsRowsSavedByEarlierVersions(t *testing.T) {
	const stored = `{"items":[{"item":{"key":"水\tみず","text":"水（みず）","meaning":"water"},"outcome":"correct","direction":"meaning_to_reading","learner_said":"みず","applied":true}],` +
		`"corrections":[{"said":"I walks.","ja":"I walk.","zh":"我走路。","note":"verb"}]}`
	ctx := t.Context()
	s := openTestStore(t)
	id, err := s.StartLiveSession(ctx, 7, time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC), "live-model", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s.db, `UPDATE live_sessions SET review=? WHERE id=?`, stored, id)
	got, _, err := s.LiveReviewSession(ctx, 7, id)
	if err != nil {
		t.Fatal(err)
	}
	want := live.Review{
		Items: []live.ReviewItem{{
			Item:    live.Item{Key: "水\tみず", Text: "水（みず）", Meaning: "water"},
			Outcome: live.Correct, Direction: string(domain.WordMeaningReading), LearnerSaid: "みず", Applied: true,
		}},
		Corrections: []learner.Correction{{Said: "I walks.", Target: "I walk.", Meaning: "我走路。", Note: "verb"}},
	}
	if !reflect.DeepEqual(*got.Review, want) {
		t.Fatalf("review = %+v, want %+v", *got.Review, want)
	}
	if ok, err := s.ApplyLiveReview(ctx, 7, id, want, got.StartedAt); err != nil || !ok {
		t.Fatalf("apply: ok %v, err %v", ok, err)
	}
	var again string
	if err := s.db.QueryRowContext(ctx, `SELECT review FROM live_sessions WHERE id=?`, id).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if again != stored {
		t.Errorf("saved review = %s, want %s", again, stored)
	}
}

func TestLiveReviewMigrationMatchesFreshSchema(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "before.db")
	seedLegacyDB(t, path, 20, func(db *sql.DB) {
		mustExec(t, db, `INSERT INTO live_sessions(user_id, started_at, model, system_instruction) VALUES (7, '2026-12-01T00:00:00Z', 'm', 'p')`)
	})
	migrated, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	fresh, err := Open(ctx, filepath.Join(dir, "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()

	if got, want := liveSessionColumns(t, migrated.db), liveSessionColumns(t, fresh.db); !slices.Equal(got, want) {
		t.Errorf("migrated live_sessions = %v, want %v", got, want)
	}
	old, found, err := migrated.LiveReviewSession(ctx, 7, 1)
	if err != nil || !found || len(old.Items) != 0 || old.Review != nil {
		t.Errorf("a session from before the migration = %+v, found %v, err %v; want no items and no review", old, found, err)
	}
}

func liveSessionColumns(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name || ' ' || type || ' ' || "notnull" || ' ' || ifnull(dflt_value, '') FROM pragma_table_info('live_sessions') ORDER BY cid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	return cols
}
