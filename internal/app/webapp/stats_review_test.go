package webapp

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func newTestHandlerWithDB(t *testing.T) *Handler {
	t.Helper()
	h, _ := newTestHandlerWithStore(t)
	return h
}

// Returns the store so tests can seed rows directly: any answer recorded
// through the handlers lands at least 10 minutes in the future.
func newTestHandlerWithStore(t *testing.T) (*Handler, *sqlite.Store) {
	t.Helper()
	return newTestHandlerTeaching(t, nil)
}

// newTestHandlerTeaching is newTestHandlerWithStore for a deployment that
// teaches language with the given drills; nil is Japanese with every drill.
func newTestHandlerTeaching(t *testing.T, language *domain.StudyLanguage, drills ...study.ItemKind) (*Handler, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	cat := testutil.Catalog()
	quizzes := practice.BuildQuizzes(cat)
	scheduler := practice.NewScheduler(store)
	h, err := newHandler(Params{
		Quiz:            quizzes.Kana,
		WordQuiz:        quizzes.Word,
		VerbQuiz:        quizzes.Verb,
		AdjectiveQuiz:   quizzes.Adjective,
		ParticleQuiz:    quizzes.Particle,
		ClozeQuiz:       quizzes.Cloze,
		KanjiQuiz:       quizzes.Kanji,
		Scheduler:       scheduler,
		Courses:         store,
		Corrections:     store,
		CardSuggestions: store,
		LessonChecks:    store,
		Milestones:      store,
		Language:        language,
		Drills:          drills,
		Catalog:         cat,
		Allowlist:       NewAllowlist(""),
		DevMode:         true,
		Sessions:        NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() {
		if h.sessions != nil {
			h.sessions.Close()
		}
	})
	putSession(t, h.sessions, "test-session", 0)
	return h, store
}

// Drives a full round-trip through the real handlers the way the frontend does.
func answerKana(t *testing.T, h *Handler, wrong bool) {
	t.Helper()
	q := decodeEnvelope[quizView](t, serve(t, h.handleQuiz, "/ui/quiz?mode=hiragana&direction=forward&set=all", nil)).Data
	picked := q.Answer
	if wrong {
		picked = "WRONG-ON-PURPOSE"
	}
	serve(t, h.handleAnswer, "/ui/answer", url.Values{"kind": {"kana"}, "mode": {"hiragana"}, "direction": {"forward"}, "set": {"all"}, "key": {q.Hiragana}, "picked": {picked}, "input": {"choice"}})
}

func getStats(t *testing.T, h *Handler) statsView {
	t.Helper()
	got := decodeEnvelope[statsView](t, serve(t, h.handleStats, "/ui/stats", nil))
	if got.View != "stats" {
		t.Fatalf("view = %q, want stats", got.View)
	}
	return got.Data
}

func TestStatsReflectsRecordedProgress(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	before := time.Now()
	answerKana(t, h, false)
	answerKana(t, h, true) // wrong on purpose (likely a different item): stays in its first learning step
	after := time.Now()

	stats := getStats(t, h)
	i := slices.IndexFunc(stats.Sections, func(s statsSectionView) bool { return s.Title == "五十音" })
	if i < 0 || stats.Sections[i].Last7Days == 0 {
		t.Errorf("stats sections = %+v, want a 五十音 section with recent items", stats.Sections)
	}
	if stats.DailyTotal != 2 || len(stats.Daily) != 7 {
		t.Errorf("answer history = %d answers over %d days, want 2 over 7", stats.DailyTotal, len(stats.Daily))
	}

	// End-to-end: the full webapp answer flow (POST /ui/answer →
	// scheduler.RecordAnswer → activity row) must have marked the dev-mode
	// learner active on the answer instant's local calendar day. The handler
	// clocks the answer with its own time.Now(), so accept either day if the
	// suite crossed local midnight between the snapshot and the POST.
	days, err := store.ActivityDays(context.Background(), 0)
	if err != nil {
		t.Fatalf("ActivityDays after real answer POST: %v", err)
	}
	if len(days) != 1 {
		t.Fatalf("ActivityDays after 2 same-day answer POSTs = %v, want exactly 1 day", days)
	}
	wantDays := map[string]bool{before.Format(time.DateOnly): true, after.Format(time.DateOnly): true}
	if !wantDays[days[0]] {
		t.Errorf("activity day = %q, want one of the answer flow's local calendar days %v", days[0], wantDays)
	}
}

// Seeds one due progress row at the given instant, in the dev-mode learner's
// namespace (userID 0), mirroring sqlite's own forecast seeds.
func seedDueIn(t *testing.T, s *sqlite.Store, kind study.ItemKind, key string, due time.Time) {
	t.Helper()
	p := study.Progress{UserID: 0, ItemKind: kind, ItemKey: key, Direction: "rev", DueAt: due, LastSeen: due}
	if err := s.Upsert(context.Background(), p); err != nil {
		t.Fatalf("seed %s %s due %v: %v", kind, key, due, err)
	}
}

// The stats page renders all 7 days starting today — including zero-count
// days — plus the 30-day total, from a real store seeded across the horizon.
func TestStatsShowsSevenDayForecast(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	// Seed offsets are relative to the test's clock; -1 is overdue and folds
	// into the handler's today bucket.
	seedCounts := map[int]int{-1: 1, 0: 1, 2: 1, 5: 2}
	seedDueIn(t, store, domain.ItemKana, "あ", today.AddDate(0, 0, -1)) // overdue folds into today
	seedDueIn(t, store, domain.ItemKana, "い", today)
	seedDueIn(t, store, domain.ItemKana, "う", today.AddDate(0, 0, 2))
	seedDueIn(t, store, domain.ItemKana, "え", today.AddDate(0, 0, 5))
	seedDueIn(t, store, domain.ItemKana, "お", today.AddDate(0, 0, 5))

	stats := getStats(t, h)
	rows := stats.Forecast
	if len(rows) != 7 {
		t.Fatalf("stats rendered %d forecast days, want 7: %+v", len(rows), rows)
	}

	// Anchor on the handler's clock: rows[0] is whichever "today" handleStats
	// saw, which may be one day past the test's snapshot if the suite crossed
	// local midnight between seeding and rendering. Every other expectation
	// derives from that anchor, so the test cannot flake on the boundary.
	anchor, err := time.ParseInLocation(time.DateOnly, rows[0].Date, today.Location())
	if err != nil {
		t.Fatalf("first forecast day %q is not YYYY-MM-DD: %v", rows[0].Date, err)
	}
	anchorNoon := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 12, 0, 0, 0, today.Location())
	shift := int(anchorNoon.Sub(today).Hours() / 24) // 0 normally, 1 across a midnight crossing

	// countFor returns the expected count for the anchored offset: each seed
	// lands at (offset - shift), and anything before today folds into day 0.
	countFor := func(anchoredOffset int) int {
		n := 0
		for off, c := range seedCounts {
			landed := off - shift
			if landed == anchoredOffset || (landed < 0 && anchoredOffset == 0) {
				n += c
			}
		}
		return n
	}

	zeroDays := 0
	for i, row := range rows {
		wantDate := anchor.AddDate(0, 0, i).Format(time.DateOnly)
		if row.Date != wantDate {
			t.Errorf("forecast row %d date = %q, want %q (contiguous from anchor)", i, row.Date, wantDate)
		}
		if want := countFor(i); row.DueCount != want {
			t.Errorf("forecast day %s count = %d, want %d", row.Date, row.DueCount, want)
		}
		if row.DueCount == 0 {
			zeroDays++
		}
	}
	if zeroDays != 4 {
		t.Errorf("rendered %d zero-count days, want 4 (zero days must not be skipped)", zeroDays)
	}

	// Today holds the week's max (2), so its bar spans full width.
	if shift == 0 && rows[0].WidthPct != 100 {
		t.Errorf("today's bar width = %d%%, want 100%% for the week's busiest day", rows[0].WidthPct)
	}
	if stats.Forecast30Days != 5 {
		t.Errorf("30-day total = %d, want 5", stats.Forecast30Days)
	}
}

// A nil scheduler degrades to no forecast section at all — never a misleading
// flat-zero chart and never a panic.
func TestStatsWithoutSchedulerOmitsForecast(t *testing.T) {
	if got := getStats(t, newTestHandler(t)); len(got.Forecast) != 0 {
		t.Errorf("nil scheduler rendered a forecast: %+v", got.Forecast)
	}
}

func TestReviewListsWrongAnswerAndRetryWorks(t *testing.T) {
	h := newTestHandlerWithDB(t)
	answerKana(t, h, true) // wrong: lands in the review list

	review := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/review", nil)).Data
	var entry reviewEntryView
	for _, section := range review.Sections {
		if len(section.Entries) > 0 {
			entry = section.Entries[0]
		}
	}
	if !strings.Contains(entry.RetryHref, "focus=") || entry.Wrong != 1 {
		t.Fatalf("review entry = %+v, want one wrong answer with a focused retry", entry)
	}
	if item := pinnedItem(t, h, entry.RetryHref); item != entry.Label {
		t.Errorf("retry %s pinned %q, want the missed %q", entry.RetryHref, item, entry.Label)
	}
}
