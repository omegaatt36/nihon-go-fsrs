package webapp

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// InputMode selects how the learner answers: multiple-choice or free-text typing.
// The server falls back to InputChoice when typing does not fit the drill.
type InputMode string

const (
	InputChoice InputMode = "choice"
	InputType   InputMode = "type"
)

// Typed answers need a canonical spelling. Reading-to-meaning scores a free English
// gloss, and listening withholds the prompt itself, so typing fits neither direction.
func vocabTypeSupported(d domain.WordDirection) bool {
	return d == domain.WordKanjiReading || d == domain.WordMeaningReading
}

// historyInput maps the form's input field onto the answer-history record.
func historyInput(formInput InputMode) study.InputMode {
	if formInput == InputType {
		return study.InputType
	}
	return study.InputChoice
}

// matchesTyped reports whether a typed answer spells want. A phone keyboard
// capitalizes, doubles spaces and curls apostrophes on its own, so none of
// those is a mistake.
func matchesTyped(picked, want string) bool {
	fold := func(s string) string {
		return strings.Join(strings.Fields(strings.ReplaceAll(strings.ToLower(s), "’", "'")), " ")
	}
	return fold(picked) == fold(want)
}

// Case-fold so romaji compares case-insensitively; kana and kanji are unaffected.
func normalizeAnswer(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
