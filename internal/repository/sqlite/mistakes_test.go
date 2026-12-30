package sqlite

import (
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestMistakesCountARetriedAnswerOnceAndExpire(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	old := learner.Mistake{Kind: domain.ItemVocab, Key: "切手\tきって", Direction: "kanji_to_reading", Expected: "きって", Picked: "きて", At: now.Add(-100 * 24 * time.Hour)}
	if err := s.SaveMistake(t.Context(), 1, "old", old); err != nil {
		t.Fatal(err)
	}
	fresh := old
	fresh.At = now
	for range 2 {
		if err := s.SaveMistake(t.Context(), 1, "lost-response", fresh); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveMistake(t.Context(), 2, "lost-response", fresh); err != nil {
		t.Fatal(err)
	}
	got, err := s.MistakesSince(t.Context(), 1, now.Add(-365*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != fresh {
		t.Fatalf("mistakes = %+v, want the fresh one once and the old one pruned", got)
	}
	if err := s.ResetKind(t.Context(), 1, domain.ItemVocab); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.MistakesSince(t.Context(), 1, time.Time{}); len(got) != 0 {
		t.Errorf("after reset: %+v", got)
	}
	if got, _ := s.MistakesSince(t.Context(), 2, time.Time{}); len(got) != 1 {
		t.Errorf("another learner's mistake was touched: %+v", got)
	}
}
