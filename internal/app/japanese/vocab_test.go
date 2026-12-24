package japanese

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func newTestScheduler(t *testing.T) (*practice.Scheduler, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:): %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return practice.NewScheduler(store), store
}

func firstWord(t *testing.T, level domain.JLPTLevel) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == level {
			return w
		}
	}
	t.Fatalf("no word at level %s", level)
	return domain.Word{}
}

// A word to learn next that cannot start today must not hold the round to its
// own shape while words of the other one are due.
func TestWordsToLearnNextWaitForASlot(t *testing.T) {
	scheduler, store := newTestScheduler(t)
	ctx, now := t.Context(), time.Now()
	reserved, waiting := firstWord(t, domain.LevelN5), firstWord(t, domain.LevelN4)
	for _, w := range []domain.Word{reserved, waiting} {
		if err := store.Mark(ctx, 0, w.ItemKey(), domain.MarkNext); err != nil {
			t.Fatal(err)
		}
	}
	if err := scheduler.SaveDailyPlan(ctx, 0, study.DailyPlan{NewLimit: 1, Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.IntroduceItem(ctx, 0, domain.ItemVocab, reserved.ItemKey(), now); err != nil || !ok {
		t.Fatalf("IntroduceItem = %v, %v", ok, err)
	}
	if got := nextWords(ctx, scheduler, 0, now); len(got) != 1 || !got[reserved.ItemKey()] {
		t.Errorf("words to learn next = %v, want only the one with a slot, %q", got, reserved.ItemKey())
	}

	if err := scheduler.RecordAnswer(ctx, 0, domain.ItemVocab, string(domain.WordKanjiReading), reserved.ItemKey(), true, study.InputChoice, now); err != nil {
		t.Fatal(err)
	}
	if got := nextWords(ctx, scheduler, 0, now); len(got) != 0 {
		t.Errorf("words to learn next after the answer = %v, want none", got)
	}
}

func TestAddNextWordsKeepsTheRoundsOwnPool(t *testing.T) {
	words := testutil.Words()
	next := firstWord(t, domain.LevelN4)
	known := firstWord(t, domain.LevelN5)
	filter := func(pool []domain.Word) []domain.Word {
		return slices.DeleteFunc(pool, func(w domain.Word) bool { return w.ItemKey() == known.ItemKey() })
	}
	got := addNextWords(domain.SetN5, filter, map[string]bool{next.ItemKey(): true})(words)
	for _, w := range got {
		if w.ItemKey() == known.ItemKey() || (w.Level != domain.LevelN5 && w.ItemKey() != next.ItemKey()) {
			t.Errorf("pool holds %s (%s)", w.Kanji, w.Level)
		}
	}
	if !slices.ContainsFunc(got, func(w domain.Word) bool { return w.ItemKey() == next.ItemKey() }) {
		t.Error("pool lacks the word to learn next")
	}
}

func TestScoreAccepted(t *testing.T) {
	accepted := []string{"会う", "逢う", "遭う"}
	cases := []struct {
		name     string
		picked   string
		accepted []string
		want     bool
	}{
		{"matches primary", "会う", accepted, true},
		{"matches alt spelling", "逢う", accepted, true},
		{"matches second alt", "遭う", accepted, true},
		{"no match", "誤答", accepted, false},
		{"case-insensitive romaji", "Au", []string{"au", "あう"}, true},
		{"whitespace-tolerant", "  会う  ", accepted, true},
		{"empty accepted list scores nothing", "", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scoreAccepted(tc.picked, tc.accepted); got != tc.want {
				t.Fatalf("scoreAccepted(%q, %v) = %v, want %v", tc.picked, tc.accepted, got, tc.want)
			}
		})
	}
}

// Isolates the helper so a new direction missing from the table fails fast in
// one lookup. Listening is the carve-out where audio IS the prompt.
func TestPromptAudioAllowedByDirection(t *testing.T) {
	cases := []struct {
		d    domain.WordDirection
		want bool
	}{
		{domain.WordKanjiReading, false},
		{domain.WordReadingMeaning, true},
		{domain.WordMeaningReading, false},
		{domain.WordListening, true},
	}
	for _, c := range cases {
		if got := promptAudioAllowed(c.d); got != c.want {
			t.Errorf("promptAudioAllowed(%s) = %v, want %v", c.d, got, c.want)
		}
	}
}
