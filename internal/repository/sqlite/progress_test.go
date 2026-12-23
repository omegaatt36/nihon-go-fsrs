package sqlite

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// reviewMemory is a Review-state memory with the given stability, for rows whose retrievability matters.
func reviewMemory(stability float64, lastSeen time.Time) study.Progress {
	return study.Progress{State: fsrs.Review, Stability: stability, Difficulty: 5, DueAt: lastSeen, LastSeen: lastSeen}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenMigrationIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nihon-go.db")

	s1, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", State: fsrs.Review, Stability: 4.5, Difficulty: 6.25, DueAt: now, Correct: 5, Wrong: 1, LastSeen: now}
	if err := s1.Upsert(ctx, want); err != nil {
		t.Fatalf("upsert before reopen failed: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("close failed: %v", err)
	}

	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open (re-migrate) failed: %v", err)
	}
	defer s2.Close()

	got, ok, err := s2.Get(ctx, 1, domain.ItemKana, "", "あ")
	if err != nil {
		t.Fatalf("get after reopen failed: %v", err)
	}
	if !ok {
		t.Fatal("get after reopen: row not found, data lost across migration re-run")
	}
	if got.State != want.State || got.Stability != want.Stability || got.Correct != want.Correct || got.Wrong != want.Wrong {
		t.Errorf("get after reopen = %+v, want %+v", got, want)
	}
}

func TestUpsertAndGetRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if _, ok, err := s.Get(ctx, 1, domain.ItemVocab, "", "水\tみず"); err != nil {
		t.Fatalf("get on empty store failed: %v", err)
	} else if ok {
		t.Fatal("get on empty store: want ok=false")
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	p := study.Progress{
		UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず",
		State: fsrs.Learning, Stability: 2.5, Difficulty: 7.125, RemainingSteps: 1,
		DueAt: now, Correct: 4, Wrong: 2, LastSeen: now,
	}
	if err := s.Upsert(ctx, p); err != nil {
		t.Fatalf("upsert failed: %v", err)
	}

	got, ok, err := s.Get(ctx, 1, domain.ItemVocab, "", "水\tみず")
	if err != nil || !ok {
		t.Fatalf("get after upsert: ok=%v err=%v", ok, err)
	}
	if got.UserID != p.UserID || got.ItemKind != p.ItemKind || got.ItemKey != p.ItemKey ||
		got.State != p.State || got.Stability != p.Stability || got.Difficulty != p.Difficulty || got.RemainingSteps != p.RemainingSteps ||
		got.Correct != p.Correct || got.Wrong != p.Wrong ||
		!got.DueAt.Equal(p.DueAt) || !got.LastSeen.Equal(p.LastSeen) {
		t.Errorf("get after upsert = %+v, want %+v", got, p)
	}

	updated := p
	updated.State = fsrs.Review
	updated.Stability = 9
	updated.Correct = 5
	if err := s.Upsert(ctx, updated); err != nil {
		t.Fatalf("second upsert failed: %v", err)
	}
	got, ok, err = s.Get(ctx, 1, domain.ItemVocab, "", "水\tみず")
	if err != nil || !ok {
		t.Fatalf("get after second upsert: ok=%v err=%v", ok, err)
	}
	if got.State != fsrs.Review || got.Stability != 9 || got.Correct != 5 {
		t.Errorf("get after second upsert = %+v, want State=Review Stability=9 Correct=5", got)
	}
}

func TestDueOrdersMostOverdueFirstAndExcludesFuture(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	items := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "overdue-hour", DueAt: now.Add(-time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "overdue-minute", DueAt: now.Add(-time.Minute), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "not-due-yet", DueAt: now.Add(time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "wrong-kind", DueAt: now.Add(-time.Hour), LastSeen: now},
	}
	for _, it := range items {
		if err := s.Upsert(ctx, it); err != nil {
			t.Fatalf("upsert %+v failed: %v", it, err)
		}
	}

	due, err := s.Due(ctx, 1, domain.ItemKana, "", now, 10)
	if err != nil {
		t.Fatalf("Due failed: %v", err)
	}
	if len(due) != 2 {
		t.Fatalf("Due returned %d items, want 2 (not-due-yet and wrong-kind must be excluded); got %+v", len(due), due)
	}
	if due[0].ItemKey != "overdue-hour" || due[1].ItemKey != "overdue-minute" {
		t.Errorf("Due order = [%s, %s], want [overdue-hour, overdue-minute] (most overdue first)", due[0].ItemKey, due[1].ItemKey)
	}
}

func TestSeenKeys(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Now().UTC()

	for _, key := range []string{"あ", "い"} {
		if err := s.Upsert(ctx, study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: key, DueAt: now, LastSeen: now}); err != nil {
			t.Fatalf("upsert %s failed: %v", key, err)
		}
	}

	seen, err := s.SeenKeys(ctx, 1, domain.ItemKana, "")
	if err != nil {
		t.Fatalf("SeenKeys failed: %v", err)
	}
	if len(seen) != 2 {
		t.Fatalf("SeenKeys = %v, want 2 entries", seen)
	}
	if _, ok := seen["あ"]; !ok {
		t.Error("SeenKeys missing あ")
	}
	if _, ok := seen["う"]; ok {
		t.Error("SeenKeys unexpectedly contains う")
	}
}

func TestStatsAggregation(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

	items := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "a", DueAt: now.Add(-time.Hour), Correct: 1, Wrong: 1, LastSeen: now.Add(-time.Hour)},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "b", DueAt: now.Add(time.Hour), Correct: 2, Wrong: 0, LastSeen: now.Add(-30 * 24 * time.Hour)}, // outside 7-day window
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "c", State: fsrs.Review, Stability: 100, Difficulty: 5, DueAt: now.Add(-time.Hour), Correct: 3, Wrong: 0, LastSeen: now.Add(-time.Hour)},
	}
	for _, it := range items {
		if err := s.Upsert(ctx, it); err != nil {
			t.Fatalf("upsert failed: %v", err)
		}
	}

	stats, err := s.Stats(ctx, 1, domain.ItemKana, now)
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}
	if stats.Retention[0] != 2 {
		t.Errorf("Retention[0] = %d, want 2 (a and b were never recalled)", stats.Retention[0])
	}
	if stats.Retention[study.RetentionBands-1] != 1 {
		t.Errorf("Retention[top] = %d, want 1 (c was reviewed an hour ago)", stats.Retention[study.RetentionBands-1])
	}
	if stats.DueNow != 2 {
		t.Errorf("DueNow = %d, want 2 (b is not due yet)", stats.DueNow)
	}
	if stats.TotalCorrect != 6 || stats.TotalWrong != 1 {
		t.Errorf("Totals = correct=%d wrong=%d, want correct=6 wrong=1", stats.TotalCorrect, stats.TotalWrong)
	}
	if stats.Last7Days != 2 {
		t.Errorf("Last7Days = %d, want 2 (b's last_seen is 30 days old)", stats.Last7Days)
	}
	if got, want := stats.Accuracy(), 6.0/7.0; got != want {
		t.Errorf("Accuracy() = %v, want %v", got, want)
	}
}

func TestMostMissedOrdersByWrongDescendingAndExcludesZero(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Now().UTC()

	items := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "never-missed", Correct: 5, Wrong: 0, DueAt: now, LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "missed-once", Correct: 1, Wrong: 1, DueAt: now, LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "missed-thrice", Correct: 0, Wrong: 3, DueAt: now, LastSeen: now},
	}
	for _, it := range items {
		if err := s.Upsert(ctx, it); err != nil {
			t.Fatalf("upsert failed: %v", err)
		}
	}

	missed, err := s.MostMissed(ctx, 1, domain.ItemKana, 10)
	if err != nil {
		t.Fatalf("MostMissed failed: %v", err)
	}
	if len(missed) != 2 {
		t.Fatalf("MostMissed returned %d items, want 2 (never-missed must be excluded); got %+v", len(missed), missed)
	}
	if missed[0].ItemKey != "missed-thrice" || missed[1].ItemKey != "missed-once" {
		t.Errorf("MostMissed order = [%s, %s], want [missed-thrice, missed-once]", missed[0].ItemKey, missed[1].ItemKey)
	}
}

// With direction in the primary key, one item missed in three directions yields
// three rows sharing one ItemKey, so MostMissed must group by item and sum.
func TestMostMissedAggregatesAcrossDirectionsWithoutDuplicateItemKey(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Now().UTC()

	const multiDirectionKey = "会う\tあう"
	for _, direction := range []string{"kanji_to_reading", "reading_to_meaning", "meaning_to_reading"} {
		p := study.Progress{
			UserID: 1, ItemKind: domain.ItemVocab, ItemKey: multiDirectionKey, Direction: direction,
			Correct: 0, Wrong: 1, DueAt: now, LastSeen: now,
		}
		if err := s.Upsert(ctx, p); err != nil {
			t.Fatalf("upsert direction=%s failed: %v", direction, err)
		}
	}
	other := study.Progress{
		UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "kanji_to_reading",
		Correct: 0, Wrong: 1, DueAt: now, LastSeen: now,
	}
	if err := s.Upsert(ctx, other); err != nil {
		t.Fatalf("upsert second item failed: %v", err)
	}

	missed, err := s.MostMissed(ctx, 1, domain.ItemVocab, 10)
	if err != nil {
		t.Fatalf("MostMissed failed: %v", err)
	}

	seenCount := make(map[string]int, len(missed))
	for _, p := range missed {
		seenCount[p.ItemKey]++
	}
	for key, count := range seenCount {
		if count > 1 {
			t.Errorf("MostMissed returned ItemKey %q %d times, want at most once — aggregation across direction must not duplicate an item", key, count)
		}
	}

	var gotWrong int
	found := false
	for _, p := range missed {
		if p.ItemKey == multiDirectionKey {
			gotWrong = p.Wrong
			found = true
		}
	}
	if !found {
		t.Fatalf("MostMissed missing %q entirely, want it present once with wrong summed across its 3 directions; got %+v", multiDirectionKey, missed)
	}
	if gotWrong != 3 {
		t.Errorf("%q aggregated Wrong = %d, want 3 (summed across its three missed directions)", multiDirectionKey, gotWrong)
	}
}

func TestProgressIsScopedByDirection(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Now().UTC()

	kanjiToReading := study.Progress{
		UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "誰\tだれ", Direction: "kanji_to_reading",
		State: fsrs.Review, Stability: 30, Difficulty: 4, Correct: 8, Wrong: 0, DueAt: now, LastSeen: now,
	}
	meaningToReading := study.Progress{
		UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "誰\tだれ", Direction: "meaning_to_reading",
		Correct: 0, Wrong: 4, DueAt: now, LastSeen: now,
	}
	if err := s.Upsert(ctx, kanjiToReading); err != nil {
		t.Fatalf("upsert kanji_to_reading failed: %v", err)
	}
	if err := s.Upsert(ctx, meaningToReading); err != nil {
		t.Fatalf("upsert meaning_to_reading failed: %v", err)
	}

	gotEasy, ok, err := s.Get(ctx, 1, domain.ItemVocab, "kanji_to_reading", "誰\tだれ")
	if err != nil || !ok {
		t.Fatalf("Get(kanji_to_reading) ok=%v err=%v", ok, err)
	}
	if gotEasy.State != fsrs.Review || gotEasy.Stability != 30 || gotEasy.Correct != 8 || gotEasy.Wrong != 0 {
		t.Errorf("Get(kanji_to_reading) = %+v, want State=Review Stability=30 Correct=8 Wrong=0 (unaffected by the other direction's row)", gotEasy)
	}

	gotHard, ok, err := s.Get(ctx, 1, domain.ItemVocab, "meaning_to_reading", "誰\tだれ")
	if err != nil || !ok {
		t.Fatalf("Get(meaning_to_reading) ok=%v err=%v", ok, err)
	}
	if gotHard.State != fsrs.New || gotHard.Correct != 0 || gotHard.Wrong != 4 {
		t.Errorf("Get(meaning_to_reading) = %+v, want State=New Correct=0 Wrong=4 (unaffected by the other direction's row)", gotHard)
	}

	if _, ok, err := s.Get(ctx, 1, domain.ItemVocab, "reading_to_meaning", "誰\tだれ"); err != nil {
		t.Fatalf("Get(reading_to_meaning) unexpected error: %v", err)
	} else if ok {
		t.Error("Get(reading_to_meaning): want ok=false — this item was never answered in that direction")
	}
}

// Counting per row would let one item drilled in several directions push the
// progress bar past 100%, so Retention folds an item to its weakest direction.
func TestRetentionAggregatesPerItemNotPerRow(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	for _, d := range []struct {
		direction string
		memory    study.Progress
	}{
		{"kanji_to_reading", reviewMemory(100, now)},
		{"reading_to_meaning", reviewMemory(10, now.AddDate(0, 0, -30))},
		{"meaning_to_reading", reviewMemory(1, now.AddDate(0, 0, -30))},
	} {
		p := d.memory
		p.UserID, p.ItemKind, p.ItemKey, p.Direction, p.Correct = 1, domain.ItemVocab, "誰\tだれ", d.direction, 1
		if err := s.Upsert(ctx, p); err != nil {
			t.Fatalf("upsert %s failed: %v", d.direction, err)
		}
	}

	stats, err := s.Stats(ctx, 1, domain.ItemVocab, now)
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}

	total := 0
	for _, n := range stats.Retention {
		total += n
	}
	if total != 1 {
		t.Errorf("Retention sums to %d across %v, want 1 — three directions of one item must count as one item", total, stats.Retention)
	}
	weakest := study.RetentionBand(reviewMemory(1, now.AddDate(0, 0, -30)).Retrievability(now))
	if stats.Retention[weakest] != 1 {
		t.Errorf("Retention = %v, want the item in band %d (its weakest direction), not its strongest", stats.Retention, weakest)
	}
}

// One ordering must span every kind and direction for the mixed review queue,
// re-covering not-yet-due exclusion duplicated here rather than delegated to Due.
func TestDueAcrossKindsOrdersMostOverdueFirstAcrossKinds(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	items := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "k-oldest", Direction: "", DueAt: now.Add(-time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "v-middle", Direction: "kanji_to_reading", DueAt: now.Add(-30 * time.Minute), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVerb, ItemKey: "b-newest", Direction: "masu", DueAt: now.Add(-10 * time.Minute), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "k-not-due", Direction: "", DueAt: now.Add(time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "v-not-due", Direction: "kanji_to_reading", DueAt: now.Add(2 * time.Hour), LastSeen: now},
	}
	for _, it := range items {
		if err := s.Upsert(ctx, it); err != nil {
			t.Fatalf("upsert %+v failed: %v", it, err)
		}
	}

	due, err := s.DueAcrossKinds(ctx, 1, now, 10)
	if err != nil {
		t.Fatalf("DueAcrossKinds failed: %v", err)
	}
	if len(due) != 3 {
		t.Fatalf("DueAcrossKinds returned %d items, want 3 (both not-due rows must be excluded); got %+v", len(due), due)
	}

	wantOrder := []string{"k-oldest", "v-middle", "b-newest"}
	for i, want := range wantOrder {
		if due[i].ItemKey != want {
			t.Errorf("DueAcrossKinds[%d].ItemKey = %q, want %q (order = %v)", i, due[i].ItemKey, want, due)
		}
	}

	// Unlike Due, the caller cannot infer kind/direction from the call itself,
	// so every cross-kind row must carry its own.
	if due[1].ItemKind != domain.ItemVocab || due[1].Direction != "kanji_to_reading" {
		t.Errorf("DueAcrossKinds[1] = %+v, want ItemKind=vocab Direction=kanji_to_reading", due[1])
	}
	if due[2].ItemKind != domain.ItemVerb || due[2].Direction != "masu" {
		t.Errorf("DueAcrossKinds[2] = %+v, want ItemKind=verb Direction=masu", due[2])
	}
}

// A fresh install has no rows, so the mixed queue degrades to nothing due
// instead of failing.
func TestDueAcrossKindsOnEmptyStore(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	due, err := s.DueAcrossKinds(ctx, 1, time.Now().UTC(), 10)
	if err != nil {
		t.Fatalf("DueAcrossKinds on empty store failed: %v", err)
	}
	if len(due) != 0 {
		t.Errorf("DueAcrossKinds on empty store = %+v, want empty", due)
	}
}

// Counts span every direction of a kind. A kind with no due rows stays out
// of the map entirely instead of appearing with 0.
func TestDueCountsPerKind(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	items := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "k1", Direction: "", DueAt: now.Add(-time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "k2", Direction: "", DueAt: now.Add(-time.Minute), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "k3-not-due", Direction: "", DueAt: now.Add(time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "v1", Direction: "kanji_to_reading", DueAt: now.Add(-time.Hour), LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVerb, ItemKey: "b1-not-due", Direction: "masu", DueAt: now.Add(time.Hour), LastSeen: now},
	}
	for _, it := range items {
		if err := s.Upsert(ctx, it); err != nil {
			t.Fatalf("upsert %+v failed: %v", it, err)
		}
	}

	counts, err := s.DueCounts(ctx, 1, now)
	if err != nil {
		t.Fatalf("DueCounts failed: %v", err)
	}
	if counts[domain.ItemKana] != 2 {
		t.Errorf("DueCounts[kana] = %d, want 2 (k3-not-due must be excluded)", counts[domain.ItemKana])
	}
	if counts[domain.ItemVocab] != 1 {
		t.Errorf("DueCounts[vocab] = %d, want 1", counts[domain.ItemVocab])
	}
	if n, ok := counts[domain.ItemVerb]; ok {
		t.Errorf("DueCounts[verb] = %d present in map, want absent (zero due items)", n)
	}
}

func TestDueCountsOnEmptyStore(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	counts, err := s.DueCounts(ctx, 1, time.Now().UTC())
	if err != nil {
		t.Fatalf("DueCounts on empty store failed: %v", err)
	}
	if len(counts) != 0 {
		t.Errorf("DueCounts on empty store = %v, want empty", counts)
	}
}

func TestKnownUsers(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	users, err := s.KnownUsers(ctx)
	if err != nil {
		t.Fatalf("known users on empty store failed: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("known users on empty store = %v, want none", users)
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, p := range []study.Progress{
		{UserID: 42, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", DueAt: now, LastSeen: now},
		{UserID: 7, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "", DueAt: now, LastSeen: now},
		{UserID: 7, ItemKind: domain.ItemKana, ItemKey: "い", Direction: "read", DueAt: now, LastSeen: now},
		{UserID: 42, ItemKind: domain.ItemVocab, ItemKey: "火\tha", Direction: "reverse", DueAt: now, LastSeen: now},
		{UserID: -5, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", DueAt: now, LastSeen: now},
	} {
		if err := s.Upsert(ctx, p); err != nil {
			t.Fatalf("upsert %+v failed: %v", p, err)
		}
	}

	users, err = s.KnownUsers(ctx)
	if err != nil {
		t.Fatalf("known users failed: %v", err)
	}
	if len(users) != 2 || users[0] != 7 || users[1] != 42 {
		t.Fatalf("known users = %v, want [7 42]", users)
	}
}

func TestRetrievabilityForTakesMaxAcrossDirections(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	stale, fresh := reviewMemory(10, now.AddDate(0, 0, -20)), reviewMemory(100, now)
	items := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "word\tあ", Direction: string(domain.WordKanjiReading), State: stale.State, Stability: stale.Stability, Difficulty: stale.Difficulty, DueAt: now, LastSeen: stale.LastSeen},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "word\tあ", Direction: string(domain.WordReadingMeaning), State: fresh.State, Stability: fresh.Stability, Difficulty: fresh.Difficulty, DueAt: now, LastSeen: fresh.LastSeen},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "new\tあ", Direction: string(domain.WordKanjiReading), DueAt: now, LastSeen: now},
		{UserID: 2, ItemKind: domain.ItemVocab, ItemKey: "other-user\tあ", Direction: string(domain.WordKanjiReading), State: fresh.State, Stability: fresh.Stability, Difficulty: fresh.Difficulty, DueAt: now, LastSeen: now},
	}
	for _, it := range items {
		if err := s.Upsert(ctx, it); err != nil {
			t.Fatalf("upsert %+v failed: %v", it, err)
		}
	}

	got, err := s.RetrievabilityFor(ctx, 1, domain.ItemVocab, now)
	if err != nil {
		t.Fatalf("RetrievabilityFor failed: %v", err)
	}
	if want := fresh.Retrievability(now); got["word\tあ"] != want {
		t.Errorf("RetrievabilityFor[word\tあ] = %v, want %v (max across directions)", got["word\tあ"], want)
	}
	if r, ok := got["new\tあ"]; !ok || r != 0 {
		t.Errorf("RetrievabilityFor[new\tあ] = %v (present=%v), want 0 present", r, ok)
	}
	if len(got) != 2 {
		t.Errorf("RetrievabilityFor returned %d keys, want 2 (user 2's rows must be excluded)", len(got))
	}
}

// An item counts as learned only once every direction it was ever answered in is in the review
// state; one direction still being learned or relearned keeps the whole item out.
func TestLearnedKeysRequiresEveryDirectionInReview(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	row := func(key, direction string, state fsrs.State) study.Progress {
		return study.Progress{
			UserID: 1, ItemKind: domain.ItemVocab, ItemKey: key, Direction: direction,
			State: state, Stability: 5, Difficulty: 5, DueAt: now, LastSeen: now,
		}
	}
	for _, p := range []study.Progress{
		row("both-review", "a", fsrs.Review),
		row("both-review", "b", fsrs.Review),
		row("one-learning", "a", fsrs.Review),
		row("one-learning", "b", fsrs.Learning),
		row("relearning", "a", fsrs.Relearning),
		row("new", "a", fsrs.New),
	} {
		if err := s.Upsert(ctx, p); err != nil {
			t.Fatalf("upsert %+v failed: %v", p, err)
		}
	}
	other := row("other-kind", "a", fsrs.Review)
	other.ItemKind = domain.ItemVerb
	if err := s.Upsert(ctx, other); err != nil {
		t.Fatalf("upsert other kind failed: %v", err)
	}

	got, err := s.LearnedKeys(ctx, 1, domain.ItemVocab)
	if err != nil {
		t.Fatalf("LearnedKeys failed: %v", err)
	}
	if _, ok := got["both-review"]; !ok || len(got) != 1 {
		t.Errorf("LearnedKeys = %v, want only both-review", got)
	}

	in, err := s.LearnedKeysIn(ctx, 1, domain.ItemVocab, "a")
	if err != nil {
		t.Fatalf("LearnedKeysIn failed: %v", err)
	}
	if keys := slices.Sorted(maps.Keys(in)); !slices.Equal(keys, []string{"both-review", "one-learning"}) {
		t.Errorf("LearnedKeysIn a = %v, want the items in review there, whatever b is in", keys)
	}
}

// TouchedSince keeps the cutoff inclusive, spans every kind and direction,
// stays inside the learner's own rows, and orders newest first.
func TestTouchedSince(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	cutoff := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

	rows := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "before", DueAt: cutoff, LastSeen: cutoff.Add(-time.Second)},
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "at-cutoff", DueAt: cutoff, LastSeen: cutoff},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "newest", Direction: "kanji_to_reading", DueAt: cutoff, LastSeen: cutoff.Add(5 * time.Hour)},
		{UserID: 1, ItemKind: domain.ItemVerb, ItemKey: "middle", Direction: "masu", DueAt: cutoff, LastSeen: cutoff.Add(time.Hour)},
		{UserID: 2, ItemKind: domain.ItemKana, ItemKey: "other-user", DueAt: cutoff, LastSeen: cutoff.Add(time.Hour)},
	}
	for _, p := range rows {
		if err := s.Upsert(ctx, p); err != nil {
			t.Fatalf("upsert %+v failed: %v", p, err)
		}
	}

	got, err := s.TouchedSince(ctx, 1, cutoff)
	if err != nil {
		t.Fatalf("TouchedSince failed: %v", err)
	}
	var keys []string
	for _, p := range got {
		keys = append(keys, p.ItemKey)
	}
	want := []string{"newest", "middle", "at-cutoff"}
	if !slices.Equal(keys, want) {
		t.Errorf("TouchedSince keys = %v, want %v", keys, want)
	}
}
