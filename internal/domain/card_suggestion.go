package domain

import (
	"context"
	"time"
)

// MaxCardSuggestions caps how many suggestions may wait for one learner, so
// an assistant cannot flood the list.
const MaxCardSuggestions = 50

// CardSuggestion is a sentence card an AI assistant suggested. Nothing is
// drilled until the learner adds it in the app, where it becomes a saved
// correction.
type CardSuggestion struct {
	ID int64
	// Source names the assistant that made the suggestion, as the learner
	// named its token or as the app called itself when it signed in.
	Source string
	// Said is what the learner wrote or said, if the card corrects it; it
	// becomes a wrong option in the drill.
	Said    string
	Target  string
	Meaning string
	Note    string
	Created time.Time
}

// Valid reports whether the suggestion could be drilled once added.
func (s CardSuggestion) Valid() bool {
	return s.Correction().Valid() && len([]rune(s.Source)) <= CorrectionMaxRunes
}

// Correction is the card the suggestion becomes when the learner adds it.
func (s CardSuggestion) Correction() Correction {
	return Correction{Said: s.Said, Target: s.Target, Meaning: s.Meaning, Note: s.Note, Created: s.Created}
}

// CardSuggestionStore keeps each learner's waiting suggestions, one per
// Japanese sentence.
type CardSuggestionStore interface {
	// SuggestCard stores s for userID, replacing a waiting suggestion with the
	// same target text, and returns it with its ID. added is false when the list
	// already holds MaxCardSuggestions other suggestions; nothing is stored then.
	SuggestCard(ctx context.Context, userID int64, s CardSuggestion) (saved CardSuggestion, added bool, err error)
	// CardSuggestions lists userID's waiting suggestions, oldest first.
	CardSuggestions(ctx context.Context, userID int64) ([]CardSuggestion, error)
	// TakeCardSuggestion removes one and returns it; found is false when
	// userID has no such id.
	TakeCardSuggestion(ctx context.Context, userID, id int64) (s CardSuggestion, found bool, err error)
}
