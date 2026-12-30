package learner

import (
	"context"
	"time"
)

const (
	OwnTextMaxRunes      = 20000
	OwnTextTitleMaxRunes = 80
	OwnTextLineMaxRunes  = 400
	OwnTextLimit         = 50
)

// OwnText is a text the learner saved to read, one sentence to a line.
type OwnText struct {
	ID        int64
	Title     string
	Sentences []string
	// Meanings is empty, or has one entry for each sentence.
	Meanings []string
	ByAI     bool
	// KnownPct is how much of the text the learner knew when it was saved, and nil when
	// nobody counted.
	KnownPct *int
	Created  time.Time
}

type OwnTextStore interface {
	// SaveOwnText reports false when the learner already has OwnTextLimit texts.
	SaveOwnText(ctx context.Context, userID int64, t OwnText) (id int64, saved bool, err error)
	OwnTexts(ctx context.Context, userID int64) ([]OwnText, error)
	DeleteOwnText(ctx context.Context, userID, id int64) (found bool, err error)
}
