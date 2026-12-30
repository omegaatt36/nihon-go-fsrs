package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

func TestCardSuggestionsKeepOnePerSentence(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	at := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)

	first, added, err := s.SuggestCard(ctx, 7, learner.CardSuggestion{Source: "Claude", Target: "駅はどこですか。", Meaning: "車站在哪裡？", Created: at})
	if err != nil || !added {
		t.Fatalf("SuggestCard = %v, %v", added, err)
	}
	again, added, err := s.SuggestCard(ctx, 7, learner.CardSuggestion{Source: "ChatGPT", Target: "駅はどこですか。", Meaning: "請問車站在哪？", Note: "は", Created: at.Add(time.Hour)})
	if err != nil || !added {
		t.Fatalf("SuggestCard again = %v, %v", added, err)
	}
	if again.ID != first.ID || !again.Created.Equal(at) {
		t.Errorf("suggested again = %+v, want id %d and the first time", again, first.ID)
	}
	if _, _, err := s.SuggestCard(ctx, 8, learner.CardSuggestion{Source: "x", Target: "駅はどこですか。", Meaning: "y", Created: at}); err != nil {
		t.Fatal(err)
	}

	got, err := s.CardSuggestions(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Source != "ChatGPT" || got[0].Meaning != "請問車站在哪？" || got[0].Note != "は" {
		t.Fatalf("suggestions = %+v, want the one sentence with the latest fields", got)
	}

	tests := []struct {
		name      string
		userID    int64
		id        int64
		wantFound bool
	}{
		{name: "another learner's suggestion", userID: 8, id: first.ID},
		{name: "unknown id", userID: 7, id: first.ID + 100},
		{name: "own suggestion", userID: 7, id: first.ID, wantFound: true},
		{name: "already taken", userID: 7, id: first.ID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			taken, found, err := s.TakeCardSuggestion(ctx, tt.userID, tt.id)
			if err != nil {
				t.Fatal(err)
			}
			if found != tt.wantFound {
				t.Fatalf("found = %v, want %v", found, tt.wantFound)
			}
			if found && (taken.Target != "駅はどこですか。" || taken.Source != "ChatGPT") {
				t.Errorf("taken = %+v", taken)
			}
		})
	}
	if left, err := s.CardSuggestions(ctx, 7); err != nil || len(left) != 0 {
		t.Errorf("suggestions after take = %+v, %v, want none", left, err)
	}
}

func TestCardSuggestionsStopAtTheCap(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	at := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	for i := range learner.MaxCardSuggestions {
		if _, added, err := s.SuggestCard(ctx, 7, learner.CardSuggestion{Source: "Claude", Target: fmt.Sprintf("文%d。", i), Meaning: "句", Created: at}); err != nil || !added {
			t.Fatalf("suggestion %d: added %v, %v", i, added, err)
		}
	}
	if _, added, err := s.SuggestCard(ctx, 7, learner.CardSuggestion{Source: "Claude", Target: "もう一つ。", Meaning: "再一句", Created: at}); err != nil || added {
		t.Fatalf("a suggestion past the cap: added %v, %v, want refused", added, err)
	}
	if _, added, err := s.SuggestCard(ctx, 7, learner.CardSuggestion{Source: "Claude", Target: "文0。", Meaning: "改過的句", Created: at}); err != nil || !added {
		t.Fatalf("replacing a waiting suggestion at the cap: added %v, %v, want stored", added, err)
	}
}
