package webapp

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func findKanjiWord(t *testing.T) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == domain.LevelN5 && w.Kanji != "" && w.Kanji != w.Kana && formSafe(w.Kanji, w.Kana, w.Romaji, w.Simple) {
			return w
		}
	}
	t.Fatal("no N5 word written in kanji safe for a raw-encoded form POST")
	return domain.Word{}
}

func seedReviewCard(t *testing.T, store *sqlite.Store, direction domain.WordDirection, key string, stability float64) {
	t.Helper()
	now := time.Now()
	if err := store.Upsert(context.Background(), study.Progress{
		ItemKind:   domain.ItemVocab,
		ItemKey:    key,
		Direction:  string(direction),
		State:      fsrs.Review,
		Stability:  stability,
		Difficulty: 5,
		DueAt:      now.Add(-time.Hour),
		LastSeen:   now.Add(-time.Duration(stability) * 24 * time.Hour),
		Correct:    4,
	}); err != nil {
		t.Fatalf("seed review card: %v", err)
	}
}

func TestStableReadingIsTypedInReview(t *testing.T) {
	cases := []struct {
		name      string
		direction domain.WordDirection
		stability float64
		wantView  string
	}{
		{name: "stable reading", direction: domain.WordKanjiReading, stability: 14, wantView: "type_vocab"},
		{name: "young reading", direction: domain.WordKanjiReading, stability: 13, wantView: "vocab_quiz"},
		{name: "stable meaning", direction: domain.WordReadingMeaning, stability: 60, wantView: "vocab_quiz"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			word := findKanjiWord(t)
			seedReviewCard(t, store, tc.direction, word.ItemKey(), tc.stability)
			targets := []string{
				"/ui/quiz?kind=due",
				"/ui/quiz?kind=vocab&set=all&direction=" + string(tc.direction) + "&focus=" + url.QueryEscape(word.ItemKey()),
			}
			for _, target := range targets {
				got := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, target, nil))
				if got.View != tc.wantView || got.Data.Recall != (tc.wantView == "type_vocab") || got.Data.Word.ItemKey() != word.ItemKey() {
					t.Errorf("%s: question = %s Recall=%v for %q, want %s", target, got.View, got.Data.Recall, got.Data.Word.ItemKey(), tc.wantView)
				}
			}
		})
	}
}
