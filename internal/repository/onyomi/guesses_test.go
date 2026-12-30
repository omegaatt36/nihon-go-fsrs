package onyomi

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
)

func TestOnyomiGuessesKeepTheFirstOne(t *testing.T) {
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := NewGuesses(store)
	at := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	first := domain.OnyomiGuess{Char: "国", Rule: "k", Correct: true, At: at}
	other := domain.OnyomiGuess{Char: "東", Rule: "ng", Taught: true, At: at.Add(time.Minute)}
	again := domain.OnyomiGuess{Char: "国", Rule: "k", Taught: true, At: at.Add(time.Hour)}
	for _, g := range []domain.OnyomiGuess{first, other, again} {
		if err := s.SaveOnyomiGuess(ctx, 7, g); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.OnyomiGuesses(ctx, 7); err != nil || !slices.Equal(got, []domain.OnyomiGuess{first, other}) {
		t.Errorf("guesses = %+v, %v; want the first at each kanji, oldest first", got, err)
	}
	if got, err := s.OnyomiGuesses(ctx, 8); err != nil || len(got) != 0 {
		t.Errorf("learner 8 sees %+v, %v", got, err)
	}

	if err := store.ResetKind(ctx, 7, domain.ItemKanji); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.OnyomiGuesses(ctx, 7); len(got) != 2 {
		t.Errorf("resetting the kanji drill left %d guesses, want 2", len(got))
	}
	if err := store.ResetKind(ctx, 7, domain.ItemOnyomi); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.OnyomiGuesses(ctx, 7); len(got) != 0 {
		t.Errorf("resetting the drill left %+v", got)
	}
}
