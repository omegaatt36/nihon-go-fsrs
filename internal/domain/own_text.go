package domain

import (
	"context"
	"strings"
	"time"
)

const (
	// OwnTextMaxRunes caps one saved text. The lines of a 25-minute episode run to
	// some 5,000 to 10,000 characters, and those of most films fit too.
	OwnTextMaxRunes = 20000
	// OwnTextTitleMaxRunes caps its title.
	OwnTextTitleMaxRunes = 80
	// OwnTextLineMaxRunes caps one sentence, which the reader looks up whole.
	OwnTextLineMaxRunes = 400
	// OwnTextLimit is how many texts one learner can keep.
	OwnTextLimit = 50
)

// OwnText is a text only its learner reads: one they pasted, or one written
// for them.
type OwnText struct {
	ID    int64
	Title string
	// Sentences are the text's lines in order, none of them holding a line break.
	Sentences []string
	// Meanings holds one translation per sentence, or none at all.
	Meanings []string
	// ByAI marks a text the AI wrote, which can hold mistakes.
	ByAI bool
	// KnownPct is the share of its words the learner had mastered when they
	// saved it; nil when that was not measured.
	KnownPct *int
	Created  time.Time
}

// OwnTextStore keeps each learner's own texts.
type OwnTextStore interface {
	// SaveOwnText stores t for userID and returns its new ID. saved is false
	// when the learner already keeps OwnTextLimit texts.
	SaveOwnText(ctx context.Context, userID int64, t OwnText) (id int64, saved bool, err error)
	// OwnTexts lists userID's texts, newest first.
	OwnTexts(ctx context.Context, userID int64) ([]OwnText, error)
	// DeleteOwnText removes one; found is false when userID has no such id.
	DeleteOwnText(ctx context.Context, userID, id int64) (found bool, err error)
}

// HasKana reports whether s holds any kana, as every Japanese text does and a
// Chinese one does not.
func HasKana(s string) bool { return strings.ContainsFunc(s, isKana) }
