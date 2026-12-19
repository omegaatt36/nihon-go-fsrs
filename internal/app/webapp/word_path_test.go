package webapp

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestWordPathHiddenWithoutDB(t *testing.T) {
	if path := getHome(t, newTestHandler(t)).WordPath; path.Show {
		t.Errorf("WordPath = %+v, want hidden without a scheduler", path)
	}
}

func TestWordPathStartsAtN5(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	total := len(h.vocabPoolKeys[domain.SetN5])
	path := getHome(t, h).WordPath
	want := wordPathView{Show: true, Set: "n5", Label: "N5", Total: total, Unseen: total, DaysLeft: (total + 4) / 5}
	if path != want {
		t.Errorf("WordPath = %+v, want %+v", path, want)
	}
}

func TestWordPathCountsLearnedLearningAndKnown(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	keys := h.vocabPoolKeys[domain.SetN5]
	seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), keys[0])
	seedDueProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), keys[1])
	if _, err := store.IntroduceItem(context.Background(), 0, domain.ItemVocab, keys[2], time.Now()); err != nil {
		t.Fatalf("IntroduceItem: %v", err)
	}
	if err := h.scheduler.Mark(context.Background(), 0, keys[3], domain.MarkKnown); err != nil {
		t.Fatalf("Mark: %v", err)
	}

	path := getHome(t, h).WordPath
	if path.Set != "n5" || path.Learned != 2 || path.Learning != 2 || path.Unseen != len(keys)-4 {
		t.Errorf("WordPath = %+v, want n5 with 2 learned, 2 learning, %d unseen", path, len(keys)-4)
	}
}

func TestWordPathMovesOnWhenALevelIsLearned(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	for _, key := range h.vocabPoolKeys[domain.SetN5] {
		seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), key)
	}
	if path := getHome(t, h).WordPath; path.Set != "n4" || path.Learned != 0 {
		t.Errorf("WordPath = %+v, want n4 once every N5 word is learned", path)
	}
}

func TestWordPathLimitFollowsPlan(t *testing.T) {
	if got := wordPathLimit(study.DailyPlan{NewLimit: 8}, true); got != 8 {
		t.Errorf("wordPathLimit = %d, want 8", got)
	}
	if got := wordPathLimit(study.DailyPlan{NewLimit: 8}, false); got != 0 {
		t.Errorf("wordPathLimit without a plan = %d, want 0", got)
	}
}
