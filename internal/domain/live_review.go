package domain

import (
	"context"
	"strings"
	"time"
	"unicode"
)

// LiveReviewWindow is how long after a Live conversation starts its results
// may still be written to the schedule, so a review lands near the time the
// learner actually answered.
const LiveReviewWindow = 6 * time.Hour

// LiveItem is one item the coach was given to quiz in a Live conversation.
// Only vocabulary is listed: a spoken answer maps cleanly onto a word's
// meaning-to-word or word-to-meaning card, and onto nothing else.
type LiveItem struct {
	Key     string `json:"key"`
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
}

// LiveOutcome is how the learner did on one item, judged from the transcript.
type LiveOutcome string

const (
	LiveNotAsked LiveOutcome = "not_asked"
	LiveCorrect  LiveOutcome = "correct"
	// LiveHinted is a right answer that came only after a hint about the sound.
	LiveHinted LiveOutcome = "correct_after_hint"
	LiveWrong  LiveOutcome = "wrong"
	// LiveRevealed is "I don't know": the coach gave the answer.
	LiveRevealed LiveOutcome = "revealed"
	// LiveUnclear covers an attempt that cannot be judged, including one whose
	// quoted answer is not in the learner's own turns.
	LiveUnclear LiveOutcome = "unclear"
)

// Writes reports whether the outcome goes into the schedule, and as a right
// or a wrong answer. Hinted and unclear attempts are left out because neither
// grade would be honest.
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

// LiveReviewItem is the judged outcome for one listed item.
type LiveReviewItem struct {
	Item    LiveItem    `json:"item"`
	Outcome LiveOutcome `json:"outcome"`
	// Direction is the word card the attempt answers: WordMeaningReading when
	// the learner had to say the Japanese, WordReadingMeaning when they had
	// to give its meaning.
	Direction WordDirection `json:"direction"`
	// LearnerSaid quotes the learner's answer from the transcript.
	LearnerSaid string `json:"learner_said"`
	Applied     bool   `json:"applied"`
}

// LiveReview is a conversation's judged items, kept so it is judged once.
type LiveReview struct {
	Items []LiveReviewItem `json:"items"`
	// Corrections are learner lines worth practising, which the learner may
	// add to their mistakes notebook.
	Corrections []LiveCorrection `json:"corrections,omitempty"`
}

// LiveMaxCorrections caps the corrections one conversation's review offers,
// so the review stays short enough to read after speaking.
const LiveMaxCorrections = 5

// LiveCorrection is a line the learner said in a Live conversation and a
// more natural version of it.
type LiveCorrection struct {
	Said string `json:"said"`
	// Target and Meaning keep their stored names from the Japanese-only
	// review, so reviews saved before them still load.
	Target  string `json:"ja"`
	Meaning string `json:"zh"`
	Note    string `json:"note"`
}

// Correction is the line as a notebook correction.
func (c LiveCorrection) Correction() Correction {
	return Correction{Said: c.Said, Target: c.Target, Meaning: c.Meaning, Note: c.Note}
}

// CheckLiveCorrections keeps the corrections a review may offer: each quotes
// one of the learner's own turns, can be drilled, and corrects a sentence no
// earlier one did, up to LiveMaxCorrections.
func CheckLiveCorrections(cs []LiveCorrection, turns []LiveTurn) []LiveCorrection {
	var out []LiveCorrection
	seen := map[string]bool{}
	for _, c := range cs {
		if len(out) == LiveMaxCorrections {
			break
		}
		said := normalizeSpoken(c.Said)
		if said == "" || !learnerSaid(turns, said) || !c.Correction().Valid() || seen[sentenceText(c.Target)] {
			continue
		}
		seen[sentenceText(c.Target)] = true
		out = append(out, c)
	}
	return out
}

// LiveReviewSession is what grading needs from one recorded conversation.
type LiveReviewSession struct {
	StartedAt time.Time
	Items     []LiveItem
	Turns     []LiveTurn
	Review    *LiveReview
	Applied   bool
}

// LiveReviewStore keeps a conversation's quizzable items and its review.
type LiveReviewStore interface {
	SaveLiveItems(ctx context.Context, userID, id int64, items []LiveItem) error
	LiveReviewSession(ctx context.Context, userID, id int64) (s LiveReviewSession, found bool, err error)
	// SaveLiveReview stores the first review only; saved is false when one exists.
	SaveLiveReview(ctx context.Context, userID, id int64, review LiveReview) (saved bool, err error)
	// ApplyLiveReview replaces the review with its applied flags once; ok is
	// false when it was already applied.
	ApplyLiveReview(ctx context.Context, userID, id int64, review LiveReview, at time.Time) (ok bool, err error)
}

// CheckLiveAttempt downgrades an attempt the transcript does not back up. The
// quoted answer must appear in one of the learner's own turns, and a right
// answer in Japanese must actually contain the word.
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

// containsWord accepts the written form or the reading, and for a word that
// inflects, its stem, so 食べます still counts for 食べる.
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

// normalizeSpoken folds what speech recognition varies on: katakana versus
// hiragana, spacing, punctuation and letter case.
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
