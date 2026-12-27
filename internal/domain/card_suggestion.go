package domain

import (
	"context"
	"time"
)

const MaxCardSuggestions = 50

type CardSuggestion struct {
	ID      int64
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
	SuggestCard(ctx context.Context, userID int64, s CardSuggestion) (saved CardSuggestion, added bool, err error)
	CardSuggestions(ctx context.Context, userID int64) ([]CardSuggestion, error)
	TakeCardSuggestion(ctx context.Context, userID, id int64) (s CardSuggestion, found bool, err error)
}
