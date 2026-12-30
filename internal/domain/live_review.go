package domain

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

const LiveReviewWindow = 6 * time.Hour

type LiveItem struct {
	Key     string `json:"key"`
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
}

type LiveOutcome string

const (
	LiveNotAsked LiveOutcome = "not_asked"
	LiveCorrect  LiveOutcome = "correct"
	LiveHinted   LiveOutcome = "correct_after_hint"
	LiveWrong    LiveOutcome = "wrong"
	LiveRevealed LiveOutcome = "revealed"
	LiveUnclear  LiveOutcome = "unclear"
)

func (o LiveOutcome) Writes() (correct, write bool) {
	switch o {
	case LiveCorrect:
		return true, true
	case LiveWrong, LiveRevealed:
		return false, true
	default:
		return false, false
	}
}

type LiveReviewItem struct {
	Item        LiveItem      `json:"item"`
	Outcome     LiveOutcome   `json:"outcome"`
	Direction   WordDirection `json:"direction"`
	LearnerSaid string        `json:"learner_said"`
	Applied     bool          `json:"applied"`
}

type LiveReview struct {
	Items       []LiveReviewItem `json:"items"`
	Corrections []LiveCorrection `json:"corrections,omitempty"`
}

const LiveMaxCorrections = 5

type LiveCorrection struct {
	Said    string `json:"said"`
	Target  string `json:"ja"`
	Meaning string `json:"zh"`
	Note    string `json:"note"`
}

func (c LiveCorrection) Correction() learner.Correction {
	return learner.Correction{Said: c.Said, Target: c.Target, Meaning: c.Meaning, Note: c.Note}
}

func CheckLiveCorrections(cs []LiveCorrection, turns []LiveTurn) []LiveCorrection {
	var out []LiveCorrection
	seen := map[string]bool{}
	for _, c := range cs {
		if len(out) == LiveMaxCorrections {
			break
		}
		said := normalizeSpoken(c.Said)
		if said == "" || !learnerSaid(turns, said) || !c.Correction().Valid() || seen[learner.SentenceText(c.Target)] {
			continue
		}
		seen[learner.SentenceText(c.Target)] = true
		out = append(out, c)
	}
	return out
}

type LiveReviewSession struct {
	StartedAt time.Time
	Items     []LiveItem
	Turns     []LiveTurn
	Review    *LiveReview
	Applied   bool
}

type LiveReviewStore interface {
	SaveLiveItems(ctx context.Context, userID, id int64, items []LiveItem) error
	LiveReviewSession(ctx context.Context, userID, id int64) (s LiveReviewSession, found bool, err error)
	SaveLiveReview(ctx context.Context, userID, id int64, review LiveReview) (saved bool, err error)
	ApplyLiveReview(ctx context.Context, userID, id int64, review LiveReview, at time.Time) (ok bool, err error)
}

func CheckLiveAttempt(it LiveReviewItem, turns []LiveTurn, w Word) LiveReviewItem {
	if it.Outcome == LiveNotAsked {
		it.LearnerSaid = ""
		return it
	}
	quote := normalizeSpoken(it.LearnerSaid)
	if quote == "" || !learnerSaid(turns, quote) {
		it.Outcome = LiveUnclear
		return it
	}
	if it.Outcome == LiveCorrect && it.Direction == WordMeaningReading && !containsWord(quote, w) {
		it.Outcome = LiveUnclear
	}
	return it
}

func learnerSaid(turns []LiveTurn, quote string) bool {
	for _, t := range turns {
		if t.Role == "user" && strings.Contains(normalizeSpoken(t.Text), quote) {
			return true
		}
	}
	return false
}

func containsWord(quote string, w Word) bool {
	for _, form := range []string{w.Kanji, w.Kana} {
		form = normalizeSpoken(form)
		if form == "" {
			continue
		}
		if strings.Contains(quote, form) {
			return true
		}
		if stem := []rune(form); len(stem) >= 3 && strings.Contains(quote, string(stem[:len(stem)-1])) {
			return true
		}
	}
	return false
}

func normalizeSpoken(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c >= 'ァ' && c <= 'ヶ':
			b.WriteRune(c - 0x60)
		case unicode.IsSpace(c), unicode.IsPunct(c), unicode.IsSymbol(c):
		default:
			b.WriteRune(unicode.ToLower(c))
		}
	}
	return b.String()
}
