package webapp

import (
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestSummaryReportsWhatTheRoundAdded(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	since := now.Add(-time.Hour)

	record := func(kind study.ItemKind, key, direction string, state fsrs.State, at time.Time) {
		t.Helper()
		next := study.Progress{ItemKind: kind, ItemKey: key, Direction: direction, State: state, LastSeen: at, DueAt: at.Add(24 * time.Hour), Correct: 1}
		if err := store.RecordAnswerOnce(ctx, study.Progress{}, next, true, study.InputChoice, true, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	record(domain.ItemVocab, "水\tみず", "kanji_to_reading", fsrs.Review, since.Add(-2*time.Hour))
	record(domain.ItemVocab, "本\tほん", "kanji_to_reading", fsrs.Review, since.Add(10*time.Minute))
	record(domain.ItemKana, "あ", string(domain.DirectionForward), fsrs.Learning, since.Add(20*time.Minute))

	got := postSummary(t, h, "correct=2", "total=2", "kind=due", "round_started="+since.Format(time.RFC3339))
	g := got.Gains
	if g == nil {
		t.Fatal("summary has no gains")
	}
	if g.Met != 2 || g.Learned != 1 || len(g.Words) != 1 || g.Words[0] != h.reviewLabel(domain.ItemVocab, "本\tほん") {
		t.Errorf("gains = %+v, want 2 met and 本 learned", g)
	}
	var level *trackGainView
	for i := range g.Tracks {
		if g.Tracks[i].ID == string(domain.SetN5) {
			level = &g.Tracks[i]
		}
	}
	if level == nil || level.Added != 1 || level.Learned != 2 || level.Total != len(h.vocabPoolKeys[domain.SetN5]) {
		t.Errorf("N5 gain = %+v, want 1 of 2 learned words added", level)
	}
}

func TestSummaryWithoutAUsableStartHasNoGains(t *testing.T) {
	h := newTestHandlerWithDB(t)
	now := time.Now()
	for _, since := range []string{"", "yesterday", now.Add(-48 * time.Hour).Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339)} {
		if got := postSummary(t, h, "correct=1", "total=1", "kind=due", "round_started="+since); got.Gains != nil {
			t.Errorf("since %q: gains = %+v, want none", since, got.Gains)
		}
	}
}
