package domain

import (
	"context"
	"strings"
	"time"
)

const (
	OwnTextMaxRunes      = 20000
	OwnTextTitleMaxRunes = 80
	OwnTextLineMaxRunes  = 400
	OwnTextLimit         = 50
)

type OwnText struct {
	ID        int64
	Title     string
	Sentences []string
	Meanings  []string
	ByAI      bool
	KnownPct  *int
	Created   time.Time
}

type OwnTextStore interface {
	SaveOwnText(ctx context.Context, userID int64, t OwnText) (id int64, saved bool, err error)
	OwnTexts(ctx context.Context, userID int64) ([]OwnText, error)
	DeleteOwnText(ctx context.Context, userID, id int64) (found bool, err error)
}

func HasKana(s string) bool { return strings.ContainsFunc(s, isKana) }
