package learner

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// WeakWordMisses is how many wrong answers make a word weak.
const WeakWordMisses = 2

// WeakWord takes the word's mark and its cards in every drill.
func WeakWord(mark string, rows []study.Progress) bool {
	if mark == study.MarkWeak {
		return true
	}
	misses := 0
	for _, p := range rows {
		misses += p.Wrong
	}
	return misses >= WeakWordMisses
}

// Mnemonic is an aid to remember a word, written in one of the learner's languages.
type Mnemonic struct {
	Tip      string
	Examples []MnemonicExample
	Created  time.Time
}

type MnemonicExample struct {
	Target  string
	Reading string
	Meaning string
}

type MnemonicStore interface {
	WordMnemonic(ctx context.Context, userID int64, itemKey, locale string) (m Mnemonic, found bool, err error)
	SaveWordMnemonic(ctx context.Context, userID int64, itemKey, locale string, m Mnemonic) error
}
