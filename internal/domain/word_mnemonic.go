package domain

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// WeakWordMisses is how many misses, across a word's drills, make it a weak
// card that may ask the AI for a memory aid.
const WeakWordMisses = 2

// WeakWord reports whether a word is one the learner struggles with: they
// marked it weak, or missed it at least WeakWordMisses times in any drill.
func WeakWord(mark string, rows []study.Progress) bool {
	if mark == MarkWeak {
		return true
	}
	misses := 0
	for _, p := range rows {
		misses += p.Wrong
	}
	return misses >= WeakWordMisses
}

// WordMnemonic is an AI-written memory aid for one word: a hook that ties its
// sound or shape to its meaning, and short example sentences.
type WordMnemonic struct {
	Tip      string
	Examples []MnemonicExample
	Created  time.Time
}

// MnemonicExample is one example sentence with its kana reading and meaning
// in the learner's language.
type MnemonicExample struct {
	Japanese string
	Reading  string
	Meaning  string
}

// WordMnemonicStore keeps each learner's latest memory aid per word and
// interface language, so reopening a word does not spend the daily quota.
type WordMnemonicStore interface {
	WordMnemonic(ctx context.Context, userID int64, itemKey, locale string) (m WordMnemonic, found bool, err error)
	SaveWordMnemonic(ctx context.Context, userID int64, itemKey, locale string, m WordMnemonic) error
}
