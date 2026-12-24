package webapp

import (
	"net/url"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// missFor answers item wrong once a day for days days, the last one now.
func missFor(t *testing.T, h *Handler, userID int64, item study.DueItem, days int, now time.Time) {
	t.Helper()
	for d := days - 1; d >= 0; d-- {
		at := now.AddDate(0, 0, -d)
		if err := h.scheduler.RecordAnswer(t.Context(), userID, item.Kind, item.Direction, item.ItemKey, false, study.InputChoice, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestACardMissedForDaysRestsUntilCalledBack(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	now := time.Now()
	word := h.catalog.Words[0]
	stuck := study.DueItem{Kind: domain.ItemVocab, Direction: string(domain.WordReadingMeaning), ItemKey: word.ItemKey()}
	other := study.DueItem{Kind: domain.ItemVocab, Direction: string(domain.WordReadingMeaning), ItemKey: h.catalog.Words[1].ItemKey()}
	kana := study.DueItem{Kind: domain.ItemKana, Direction: string(domain.DirectionForward), ItemKey: "あ"}
	const userID = 0
	missFor(t, h, userID, stuck, 5, now)
	missFor(t, h, userID, other, 4, now)
	missFor(t, h, userID, kana, 6, now)

	soon := now.Add(48 * time.Hour)
	due := func() int {
		t.Helper()
		counts, err := h.scheduler.DueCounts(t.Context(), userID, soon)
		if err != nil {
			t.Fatal(err)
		}
		return counts[domain.ItemVocab] + counts[domain.ItemKana]
	}
	if got := due(); got != 2 {
		t.Errorf("due in two days = %d, want the resting word left out and the kana kept", got)
	}
	view := decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/api/review", nil)).Data
	if len(view.Resting) != 1 || view.Resting[0].Key != stuck.ItemKey || view.Resting[0].Wrong != 5 {
		t.Fatalf("resting = %+v, want only %q", view.Resting, stuck.ItemKey)
	}
	if view.PracticeCount != 2 {
		t.Errorf("notebook round = %d items, want the resting word left out", view.PracticeCount)
	}
	// A right answer in practice the learner chose leaves the rest as it is.
	if err := h.scheduler.RecordAnswer(t.Context(), userID, stuck.Kind, stuck.Direction, stuck.ItemKey, true, study.InputChoice, now); err != nil {
		t.Fatal(err)
	}
	if got := due(); got != 2 {
		t.Errorf("due after a right answer during the rest = %d, want the word still resting", got)
	}
	if home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data; home.Resting != 1 {
		t.Errorf("home counts %d resting cards, want 1", home.Resting)
	}

	view = decodeEnvelope[reviewView](t, serve(t, h.handleRestEnd, "/ui/api/review/rest/end", url.Values{
		"kind": {string(stuck.Kind)}, "direction": {stuck.Direction}, "key": {stuck.ItemKey},
	})).Data
	if len(view.Resting) != 0 {
		t.Errorf("resting after the learner called it back = %+v", view.Resting)
	}
	if got := due(); got != 3 {
		t.Errorf("due = %d, want the word back in the queue", got)
	}
	// The old misses are spent: one more does not send it straight back.
	missFor(t, h, userID, stuck, 1, now.Add(time.Minute))
	if cards, err := h.scheduler.RestingCards(t.Context(), userID, now.Add(time.Minute)); err != nil || len(cards) != 0 {
		t.Errorf("resting after one more miss = %+v, %v; want none", cards, err)
	}
}
