package learner

import (
	"context"
	"time"
)

// MaxCardSuggestions is how many may wait for one learner.
const MaxCardSuggestions = 50

// CardSuggestion is a correction someone else proposes, such as an AI assistant. It joins
// the learner's cards only when they accept it.
type CardSuggestion struct {
	ID int64
	// Source names who proposed it.
	Source  string
	Said    string
	Target  string
	Meaning string
	Note    string
	Created time.Time
}

func (s CardSuggestion) Valid() bool {
	return s.Correction().Valid() && len([]rune(s.Source)) <= CorrectionMaxRunes
}

func (s CardSuggestion) Correction() Correction {
	return Correction{Said: s.Said, Target: s.Target, Meaning: s.Meaning, Note: s.Note, Created: s.Created}
}

type CardSuggestionStore interface {
	// SuggestCard replaces a waiting suggestion for the same Target. It reports false when
	// MaxCardSuggestions others wait.
	SuggestCard(ctx context.Context, userID int64, s CardSuggestion) (saved CardSuggestion, added bool, err error)
	CardSuggestions(ctx context.Context, userID int64) ([]CardSuggestion, error)
	// TakeCardSuggestion removes the suggestion and returns it.
	TakeCardSuggestion(ctx context.Context, userID, id int64) (s CardSuggestion, found bool, err error)
}
