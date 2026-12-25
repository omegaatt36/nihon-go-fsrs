package sqlite

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestOwnTextsBelongToOneLearner(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t)
	at := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	knownPct := 0
	pasted := domain.OwnText{Title: "朝", Sentences: []string{"起きます。", "食べます。"}, KnownPct: &knownPct, Created: at}
	written := domain.OwnText{Title: "夜", Sentences: []string{"寝ます。"}, Meanings: []string{"睡覺。"}, ByAI: true, Created: at}
	first, _, err := s.SaveOwnText(ctx, 7, pasted)
	if err != nil {
		t.Fatal(err)
	}
	second, saved, err := s.SaveOwnText(ctx, 7, written)
	if err != nil || !saved || second == first {
		t.Fatalf("second save = %d, %v, %v; want a new id after %d", second, saved, err, first)
	}

	got, err := s.OwnTexts(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != second || !got[0].ByAI || !slices.Equal(got[0].Meanings, written.Meanings) ||
		got[1].Title != "朝" || !slices.Equal(got[1].Sentences, pasted.Sentences) || got[1].Meanings != nil || !got[1].Created.Equal(at) {
		t.Fatalf("own texts = %+v, want both as saved, newest first", got)
	}
	if got[0].KnownPct != nil || got[1].KnownPct == nil || *got[1].KnownPct != knownPct {
		t.Errorf("known shares = %v, %v; want none and %d", got[0].KnownPct, got[1].KnownPct, knownPct)
	}
	if other, _ := s.OwnTexts(ctx, 8); len(other) != 0 {
		t.Errorf("learner 8 sees %+v", other)
	}
	if found, err := s.DeleteOwnText(ctx, 8, second); err != nil || found {
		t.Errorf("learner 8 deleted another learner's text: %v, %v", found, err)
	}
	if found, err := s.DeleteOwnText(ctx, 7, second); err != nil || !found {
		t.Errorf("DeleteOwnText = %v, %v; want it gone", found, err)
	}
	// Devices keep reading progress under the id, so a new text must not take it over.
	if third, _, err := s.SaveOwnText(ctx, 7, written); err != nil || third <= second {
		t.Errorf("a text saved after a delete got id %d, want one after %d (%v)", third, second, err)
	}
}

func TestOwnTextsStopAtTheLimit(t *testing.T) {
	s := openTestStore(t)
	text := domain.OwnText{Title: "朝", Sentences: []string{"起きます。"}}
	for i := range domain.OwnTextLimit {
		if _, saved, err := s.SaveOwnText(t.Context(), 7, text); err != nil || !saved {
			t.Fatalf("save %d = %v, %v", i, saved, err)
		}
	}
	if _, saved, err := s.SaveOwnText(t.Context(), 7, text); err != nil || saved {
		t.Errorf("a text over the limit was saved: %v, %v", saved, err)
	}
	if _, saved, err := s.SaveOwnText(t.Context(), 8, text); err != nil || !saved {
		t.Errorf("another learner's first text = %v, %v; want it saved", saved, err)
	}
}
