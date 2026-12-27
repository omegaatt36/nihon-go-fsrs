package domain

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const CorrectionMaxRunes = 200

type Correction struct {
	ID      int64
	Said    string
	Target  string
	Meaning string
	Note    string
	Created time.Time
}

func (c Correction) Valid() bool {
	for _, s := range []string{c.Said, c.Target, c.Meaning, c.Note} {
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > CorrectionMaxRunes {
			return false
		}
	}
	return c.Target != "" && c.Meaning != "" && sentenceText(c.Said) != sentenceText(c.Target)
}

func (c Correction) Sentence() course.Sentence {
	return course.Sentence{Target: c.Target, Meaning: c.Meaning, Wrong: c.Said}
}

func sentenceText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, s)
}

type CorrectionStore interface {
	SaveCorrection(ctx context.Context, userID int64, c Correction) (Correction, error)
	Corrections(ctx context.Context, userID int64) ([]Correction, error)
	DeleteCorrection(ctx context.Context, userID, id int64) (bool, error)
}
