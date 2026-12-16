package domain

import (
	"math"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

var testNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func mustAdvance(t *testing.T, p Progress, correct bool, now time.Time) Progress {
	t.Helper()
	got, err := Advance(p, correct, now)
	if err != nil {
		t.Fatalf("Advance: %v", err)
	}
	return got
}

// reviewed returns a Progress that has graduated to the Review state: a new item answered
// correctly, then again once its 10-minute learning step is up.
func reviewed(t *testing.T, now time.Time) Progress {
	t.Helper()
	p := mustAdvance(t, Progress{}, true, now)
	p = mustAdvance(t, p, true, now.Add(10*time.Minute))
	if p.State != fsrs.Review {
		t.Fatalf("setup: State = %v, want Review", p.State)
	}
	return p
}

func TestAdvanceNewItem(t *testing.T) {
	tests := []struct {
		name      string
		correct   bool
		wantState fsrs.State
		wantDue   time.Duration
	}{
		{"correct starts the 10-minute learning step", true, fsrs.Learning, 10 * time.Minute},
		{"wrong starts the 1-minute learning step", false, fsrs.Learning, time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustAdvance(t, Progress{Correct: 1, Wrong: 2}, tt.correct, testNow)
			if got.State != tt.wantState {
				t.Errorf("State = %v, want %v", got.State, tt.wantState)
			}
			if want := testNow.Add(tt.wantDue); !got.DueAt.Equal(want) {
				t.Errorf("DueAt = %v, want %v", got.DueAt, want)
			}
			if got.Stability <= 0 || got.Difficulty < 1 {
				t.Errorf("memory = (stability %v, difficulty %v), want it initialised", got.Stability, got.Difficulty)
			}
			wantCorrect, wantWrong := 1, 2
			if tt.correct {
				wantCorrect++
			} else {
				wantWrong++
			}
			if got.Correct != wantCorrect || got.Wrong != wantWrong {
				t.Errorf("counts = (%d, %d), want (%d, %d)", got.Correct, got.Wrong, wantCorrect, wantWrong)
			}
			if !got.LastSeen.Equal(testNow) {
				t.Errorf("LastSeen = %v, want %v", got.LastSeen, testNow)
			}
		})
	}
}

func TestAdvanceGraduatesToReview(t *testing.T) {
	p := reviewed(t, testNow)
	if p.DueAt.Sub(testNow.Add(10*time.Minute)) < 24*time.Hour {
		t.Errorf("DueAt = %v, want at least a day after graduating", p.DueAt)
	}
	if p.RemainingSteps != 0 {
		t.Errorf("RemainingSteps = %d, want 0 once graduated", p.RemainingSteps)
	}
}

// A correct review pushes the next due date out further each time: stability grows with
// every successful recall.
func TestAdvanceCorrectGrowsInterval(t *testing.T) {
	p := reviewed(t, testNow)
	for i := range 3 {
		now := p.DueAt
		next := mustAdvance(t, p, true, now)
		if next.State != fsrs.Review {
			t.Fatalf("review %d: State = %v, want Review", i, next.State)
		}
		if next.Stability <= p.Stability {
			t.Errorf("review %d: Stability = %v, want > %v", i, next.Stability, p.Stability)
		}
		if next.DueAt.Sub(now) <= p.DueAt.Sub(p.LastSeen) {
			t.Errorf("review %d: interval %v did not grow past %v", i, next.DueAt.Sub(now), p.DueAt.Sub(p.LastSeen))
		}
		p = next
	}
}

// A wrong answer sends a reviewed item to relearning, due in 10 minutes, and cuts its stability.
func TestAdvanceLapse(t *testing.T) {
	p := reviewed(t, testNow)
	now := p.DueAt
	got := mustAdvance(t, p, false, now)
	if got.State != fsrs.Relearning {
		t.Errorf("State = %v, want Relearning", got.State)
	}
	if want := now.Add(10 * time.Minute); !got.DueAt.Equal(want) {
		t.Errorf("DueAt = %v, want %v", got.DueAt, want)
	}
	if got.Stability >= p.Stability {
		t.Errorf("Stability = %v, want < %v", got.Stability, p.Stability)
	}
	if got.Wrong != p.Wrong+1 || got.Correct != p.Correct {
		t.Errorf("counts = (%d, %d), want (%d, %d)", got.Correct, got.Wrong, p.Correct, p.Wrong+1)
	}
}

// Recalling an item on time must never make it harder: a Hard grade on every correct review
// would ratchet Difficulty toward its ceiling and stall the interval growth of a never-missed item.
func TestAdvanceCorrectKeepsDifficulty(t *testing.T) {
	p := reviewed(t, testNow)
	start := p.Difficulty
	for i := range 8 {
		p = mustAdvance(t, p, true, p.DueAt)
		if p.Difficulty > start+0.01 {
			t.Fatalf("review %d: Difficulty = %.2f, want <= %.2f", i, p.Difficulty, start)
		}
	}
}

// A corrupt row below the library's memory floor restarts as a new item instead of failing
// every future answer.
func TestAdvanceRestartsCorruptRow(t *testing.T) {
	for name, p := range map[string]Progress{
		"zero stability":   {State: fsrs.Review, Stability: 0, Difficulty: 5, LastSeen: testNow.Add(-time.Hour)},
		"zero difficulty":  {State: fsrs.Review, Stability: 5, Difficulty: 0, LastSeen: testNow.Add(-time.Hour)},
		"future last seen": {State: fsrs.Review, Stability: 5, Difficulty: 5, LastSeen: testNow.Add(time.Hour)},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Advance(p, true, testNow)
			if err != nil {
				t.Fatalf("Advance: %v", err)
			}
			if got.Stability < stabilityFloor || got.Difficulty < difficultyFloor {
				t.Errorf("memory = (%v, %v), want a valid state", got.Stability, got.Difficulty)
			}
		})
	}
}

func TestRetrievability(t *testing.T) {
	reviewedAt := func(stability float64, daysAgo int) Progress {
		return Progress{
			State:      fsrs.Review,
			Stability:  stability,
			Difficulty: 5,
			LastSeen:   testNow.AddDate(0, 0, -daysAgo),
		}
	}
	tests := []struct {
		name string
		p    Progress
		want float64
	}{
		{"never answered", Progress{}, 0},
		{"reset to new keeps no recall", Progress{State: fsrs.New, Stability: 5, LastSeen: testNow}, 0},
		{"just reviewed", reviewedAt(10, 0), 1},
		{"one stability ago is the 90% target", reviewedAt(10, 10), 0.9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.Retrievability(testNow); math.Abs(got-tt.want) > 0.005 {
				t.Errorf("Retrievability = %v, want %v", got, tt.want)
			}
		})
	}

	older, newer := reviewedAt(10, 30).Retrievability(testNow), reviewedAt(10, 5).Retrievability(testNow)
	if older >= newer {
		t.Errorf("retrievability 30 days on (%v) is not below 5 days on (%v)", older, newer)
	}
}

func TestRetentionBand(t *testing.T) {
	tests := []struct {
		r    float64
		want int
	}{
		{0, 0},
		{0.49, 0},
		{0.5, 1},
		{0.7, 2},
		{0.8, 3},
		{0.9, 4},
		{0.969, 4},
		{0.97, 5},
		{1, 5},
	}
	for _, tt := range tests {
		if got := RetentionBand(tt.r); got != tt.want {
			t.Errorf("RetentionBand(%v) = %d, want %d", tt.r, got, tt.want)
		}
	}
}

// ItemKey collapses あ/ア so progress carries across syllabary modes.
func TestKanaItemKey(t *testing.T) {
	k := Kana{Hiragana: "あ", Katakana: "ア", Romaji: "a", Kind: KindSeion}
	if got := k.ItemKey(); got != "あ" {
		t.Errorf("Kana.ItemKey() = %q, want %q", got, "あ")
	}
}

func TestWordItemKey(t *testing.T) {
	w := Word{Kanji: "水", Kana: "みず"}
	if got := w.ItemKey(); got != "水\tみず" {
		t.Errorf("Word.ItemKey() = %q, want %q", got, "水\tみず")
	}
}

func mustAdvanceShadow(t *testing.T, p Progress, rating string, now time.Time) Progress {
	t.Helper()
	got, err := AdvanceShadow(p, rating, now)
	if err != nil {
		t.Fatalf("AdvanceShadow(%q): %v", rating, err)
	}
	return got
}

// A new sentence's self-rating picks its first learning step; only "again"
// counts as a miss.
func TestAdvanceShadowNewSentence(t *testing.T) {
	again := mustAdvanceShadow(t, Progress{}, "again", testNow)
	hard := mustAdvanceShadow(t, Progress{}, "hard", testNow)
	good := mustAdvanceShadow(t, Progress{}, "good", testNow)

	if !again.DueAt.Equal(testNow.Add(time.Minute)) || !good.DueAt.Equal(testNow.Add(10*time.Minute)) {
		t.Errorf("again due %v, good due %v, want the 1- and 10-minute steps", again.DueAt.Sub(testNow), good.DueAt.Sub(testNow))
	}
	if !again.DueAt.Before(hard.DueAt) || !hard.DueAt.Before(good.DueAt) {
		t.Errorf("due = again %v, hard %v, good %v, want hard strictly between", again.DueAt.Sub(testNow), hard.DueAt.Sub(testNow), good.DueAt.Sub(testNow))
	}
	for name, p := range map[string]Progress{"again": again, "hard": hard, "good": good} {
		if p.State != fsrs.Learning {
			t.Errorf("%s State = %v, want Learning", name, p.State)
		}
	}
	if again.Correct != 0 || again.Wrong != 1 || hard.Correct != 1 || hard.Wrong != 0 || good.Correct != 1 || good.Wrong != 0 {
		t.Errorf("counts again %d/%d hard %d/%d good %d/%d, want 0/1 1/0 1/0",
			again.Correct, again.Wrong, hard.Correct, hard.Wrong, good.Correct, good.Wrong)
	}
}

// On a sentence in review, "hard" still passes but grows the interval less
// than "good" and raises difficulty; "again" lapses it.
func TestAdvanceShadowReviewedSentence(t *testing.T) {
	p := reviewed(t, testNow)
	now := p.DueAt
	again := mustAdvanceShadow(t, p, "again", now)
	hard := mustAdvanceShadow(t, p, "hard", now)
	good := mustAdvanceShadow(t, p, "good", now)

	if again.State != fsrs.Relearning || hard.State != fsrs.Review || good.State != fsrs.Review {
		t.Errorf("states = again %v, hard %v, good %v, want Relearning, Review, Review", again.State, hard.State, good.State)
	}
	if !hard.DueAt.Before(good.DueAt) || !hard.DueAt.After(now.Add(24*time.Hour)) {
		t.Errorf("hard interval %v, good interval %v, want hard at least a day and shorter than good", hard.DueAt.Sub(now), good.DueAt.Sub(now))
	}
	if hard.Difficulty <= good.Difficulty {
		t.Errorf("Difficulty hard %.2f, good %.2f, want hard higher", hard.Difficulty, good.Difficulty)
	}
}

// Shadow "good" and "again" must schedule exactly like a drill's right and
// wrong answers, so the two paths cannot drift apart.
func TestAdvanceShadowMatchesDrillGrades(t *testing.T) {
	for _, start := range []Progress{{}, reviewed(t, testNow)} {
		now := start.DueAt
		if now.IsZero() {
			now = testNow
		}
		for rating, correct := range map[string]bool{"good": true, "again": false} {
			if got, want := mustAdvanceShadow(t, start, rating, now), mustAdvance(t, start, correct, now); got != want {
				t.Errorf("state %v %q = %+v, want %+v", start.State, rating, got, want)
			}
		}
	}
}

func TestAdvanceShadowRejectsUnknownRating(t *testing.T) {
	for _, rating := range []string{"", "easy", "Good"} {
		if _, err := AdvanceShadow(Progress{}, rating, testNow); err == nil {
			t.Errorf("AdvanceShadow(%q) = nil error, want rejection", rating)
		}
	}
}
