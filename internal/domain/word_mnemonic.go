package domain

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const WeakWordMisses = 2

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

type WordMnemonic struct {
	Tip      string
	Examples []MnemonicExample
	Created  time.Time
}

type MnemonicExample struct {
	Japanese string
	Reading  string
	Meaning  string
}

type WordMnemonicStore interface {
	WordMnemonic(ctx context.Context, userID int64, itemKey, locale string) (m WordMnemonic, found bool, err error)
	SaveWordMnemonic(ctx context.Context, userID int64, itemKey, locale string, m WordMnemonic) error
}
