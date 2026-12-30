package live

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

// ReviewWindow is how long after a conversation its results may still change the schedule.
const ReviewWindow = 6 * time.Hour

// MaxCorrections limits the corrections kept from one conversation.
const MaxCorrections = 5

// Item is something due that the partner may ask about.
type Item struct {
	Key     string `json:"key"`
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
}

type Outcome string

const (
	NotAsked Outcome = "not_asked"
	Correct  Outcome = "correct"
	Hinted   Outcome = "correct_after_hint"
	Wrong    Outcome = "wrong"
	Revealed Outcome = "revealed"
	Unclear  Outcome = "unclear"
)

// Writes reports whether the outcome counts as an answer, and whether it is a right one.
func (o Outcome) Writes() (correct, write bool) {
	switch o {
	case Correct:
		return true, true
	case Wrong, Revealed:
		return false, true
	default:
		return false, false
	}
}

type ReviewItem struct {
	Item        Item    `json:"item"`
	Outcome     Outcome `json:"outcome"`
	Direction   string  `json:"direction"`
	LearnerSaid string  `json:"learner_said"`
	Applied     bool    `json:"applied"`
}

// Review is what the model reports about a conversation, after the checks in this package.
type Review struct {
	Items       []ReviewItem
	Corrections []learner.Correction
}

type ReviewSession struct {
	StartedAt time.Time
	Items     []Item
	Turns     []Turn
	Review    *Review
	Applied   bool
}

type ReviewStore interface {
	SaveLiveItems(ctx context.Context, userID, id int64, items []Item) error
	LiveReviewSession(ctx context.Context, userID, id int64) (s ReviewSession, found bool, err error)
	SaveLiveReview(ctx context.Context, userID, id int64, review Review) (saved bool, err error)
	ApplyLiveReview(ctx context.Context, userID, id int64, review Review, at time.Time) (ok bool, err error)
}

// Speech writes spoken text one way, so that a quote and the transcript compare equal.
type Speech func(text string) string

// PlainSpeech drops spaces, punctuation, symbols and capital letters.
func PlainSpeech(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

// CheckCorrections keeps the corrections of something the learner did say, each sentence once.
func CheckCorrections(cs []learner.Correction, turns []Turn, plain Speech) []learner.Correction {
	var out []learner.Correction
	seen := map[string]bool{}
	for _, c := range cs {
		if len(out) == MaxCorrections {
			break
		}
		said := plain(c.Said)
		if said == "" || !learnerSaid(turns, said, plain) || !c.Valid() || seen[learner.SentenceText(c.Target)] {
			continue
		}
		seen[learner.SentenceText(c.Target)] = true
		out = append(out, c)
	}
	return out
}

// CheckAttempt marks the item Unclear when the learner never said the quote. A correct answer
// must also pass answers, which gets the quote as plain writes it; nil accepts any quote.
func CheckAttempt(it ReviewItem, turns []Turn, plain Speech, answers func(quote string) bool) ReviewItem {
	if it.Outcome == NotAsked {
		it.LearnerSaid = ""
		return it
	}
	quote := plain(it.LearnerSaid)
	if quote == "" || !learnerSaid(turns, quote, plain) {
		it.Outcome = Unclear
		return it
	}
	if it.Outcome == Correct && answers != nil && !answers(quote) {
		it.Outcome = Unclear
	}
	return it
}

func learnerSaid(turns []Turn, quote string, plain Speech) bool {
	for _, t := range turns {
		if t.Role == "user" && strings.Contains(plain(t.Text), quote) {
			return true
		}
	}
	return false
}
