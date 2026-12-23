package domain

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// CorrectionMaxRunes caps each text of a saved correction.
const CorrectionMaxRunes = 200

// Correction is a line the learner said and the more natural version they
// were given, saved so the sentence drill asks for it. Said becomes a wrong
// option, so the learner practises telling their own mistake apart.
type Correction struct {
	ID      int64
	Said    string
	Target  string
	Meaning string
	Note    string
	Created time.Time
}

// Valid reports whether the correction can be drilled: a Japanese sentence
// that differs from what was said, with its meaning, each within the cap.
func (c Correction) Valid() bool {
	for _, s := range []string{c.Said, c.Target, c.Meaning, c.Note} {
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > CorrectionMaxRunes {
			return false
		}
	}
	return c.Target != "" && c.Meaning != "" && sentenceText(c.Said) != sentenceText(c.Target)
}

// Sentence is the correction as a sentence card. It belongs to no course, so
// its Course is 0, and its progress key is the corrected Japanese.
func (c Correction) Sentence() course.Sentence {
	return course.Sentence{Target: c.Target, Meaning: c.Meaning, Wrong: c.Said}
}

// sentenceText drops punctuation, symbols and spaces, so 「です。」 and 「です」 compare equal.
func sentenceText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, s)
}

// CorrectionStore keeps each learner's saved corrections, one per corrected
// sentence.
type CorrectionStore interface {
	// SaveCorrection stores c for userID, replacing an earlier one with the
	// same target text, and returns it with its ID.
	SaveCorrection(ctx context.Context, userID int64, c Correction) (Correction, error)
	// Corrections lists userID's corrections, oldest first.
	Corrections(ctx context.Context, userID int64) ([]Correction, error)
	// DeleteCorrection removes one; found is false when userID has no such id.
	DeleteCorrection(ctx context.Context, userID, id int64) (bool, error)
}
