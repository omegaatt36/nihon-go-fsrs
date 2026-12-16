package domain

import (
	"fmt"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

// ItemKind distinguishes which practice pool a Progress row tracks.
type ItemKind string

const (
	// ItemKana tracks a kana glyph, keyed by Kana.ItemKey.
	ItemKana ItemKind = "kana"
	// ItemShadow is reviewed in the reader, outside the mixed quiz pool.
	ItemShadow ItemKind = "shadow"
	// ItemVocab tracks a vocabulary word, keyed by Word.ItemKey.
	ItemVocab ItemKind = "vocab"
	// ItemVerb tracks a verb-conjugation drill item, keyed by Word.ItemKey
	// like ItemVocab. The separate kind keeps it out of vocabulary's memory state.
	ItemVerb ItemKind = "verb"
)

// ItemKinds lists every drill's kind, in the order the learner sees them.
var ItemKinds = []ItemKind{ItemKana, ItemVocab, ItemVerb, ItemAdjective, ItemParticle, ItemCloze, ItemSentence, ItemGrammar, ItemOrder, ItemCounter, ItemKanji}

// DrillDue totals the due counts of the kinds in ItemKinds. Shadow cards are
// left out because only the reader presents them, so counting them as reviews
// would promise a review the mixed queue cannot start.
func DrillDue(counts map[ItemKind]int) int {
	total := 0
	for _, kind := range ItemKinds {
		total += counts[kind]
	}
	return total
}

// RetentionBands is the number of buckets RetentionBand sorts a recall probability into.
const RetentionBands = 6

// retentionFloor[i] is the lowest retrievability that lands in band i.
var retentionFloor = [RetentionBands]float64{0, 0.5, 0.7, 0.8, 0.9, 0.97}

// RetentionBandLabels names each band for display, in the same order as retentionFloor.
var RetentionBandLabels = [RetentionBands]string{"<50%", "50–70%", "70–80%", "80–90%", "90–97%", "97%+"}

// RetentionBand returns the band index in [0, RetentionBands) for a retrievability in [0,1].
func RetentionBand(r float64) int {
	for i := RetentionBands - 1; i > 0; i-- {
		if r >= retentionFloor[i] {
			return i
		}
	}
	return 0
}

// InputMode records how an answer was produced, for the answer history. It never changes the
// grade: recognition and recall are already separate cards (one per direction), and grading a
// correct choice answer as Hard would ratchet Difficulty toward its ceiling on every review.
type InputMode int

// AnswerAttempt identifies a submission across network retries.
type AnswerAttempt struct {
	ID     string
	Picked string
}

type RecallCount struct {
	Correct int
	Total   int
}

type RecallReport struct {
	NextDay   RecallCount
	ThreeDays RecallCount
}

const (
	InputChoice InputMode = iota
	InputType
	// InputSpoken is an answer given aloud to the Live coach.
	InputSpoken
)

// Progress is one learner's FSRS memory state for one item and direction, keyed by
// (UserID, ItemKind, ItemKey, Direction). Direction keeps its raw drill value, so the type stays drill-agnostic.
// A zero State is fsrs.New: never answered, or reset by a weak mark.
type Progress struct {
	UserID    int64
	ItemKind  ItemKind
	ItemKey   string
	Direction string
	State     fsrs.State
	// Stability is the number of days over which recall probability decays to 90%.
	Stability  float64
	Difficulty float64
	// RemainingSteps counts the learning or relearning steps still ahead of the item.
	RemainingSteps int
	DueAt          time.Time
	Correct        int
	Wrong          int
	LastSeen       time.Time
}

// ProgressStats is an aggregate summary for one learner and item kind.
// Last7Days counts distinct items touched in the window, not total answers.
type ProgressStats struct {
	// Retention counts practiced items by RetentionBand of their weakest direction.
	Retention    [RetentionBands]int
	DueNow       int
	TotalCorrect int
	TotalWrong   int
	Last7Days    int
}

// ForecastDay is one learner-local calendar day of the due forecast:
// the number of progress rows due that day, across every item kind, with
// overdue rows (due before today) folded into the first day.
type ForecastDay struct {
	// Date is the learner-local calendar date, 'YYYY-MM-DD'.
	Date string
	// DueCount is the number of items due on Date.
	DueCount int
}

// Accuracy returns the cumulative correct-answer ratio in [0,1], or 0 when
// no answers have been recorded yet.
func (s ProgressStats) Accuracy() float64 {
	total := s.TotalCorrect + s.TotalWrong
	if total == 0 {
		return 0
	}
	return float64(s.TotalCorrect) / float64(total)
}

// memory is the shared FSRS scheduler with the library's default weights, a 90% retention target and
// short-term steps (a miss comes back in minutes). Fuzz spreads items learned together across
// neighboring days instead of stacking them on one. Parameters are never mutated after construction.
var memory = func() *fsrs.FSRS {
	p := fsrs.DefaultParam()
	p.EnableFuzz = true
	return fsrs.NewFSRS(p)
}()

// stabilityFloor and difficultyFloor are the lowest memory values go-fsrs accepts on a non-New card.
const (
	stabilityFloor  = 0.001
	difficultyFloor = 1.0
)

// card projects p onto the library's card. A non-New row whose memory state is below the
// library's floor (a corrupt or hand-edited row) restarts as a new card, so one bad row can never
// make an item permanently unanswerable.
func (p Progress) card(now time.Time) fsrs.Card {
	if p.State != fsrs.New && (p.Stability < stabilityFloor || p.Difficulty < difficultyFloor) {
		return fsrs.NewCard(now)
	}
	lastReview := p.LastSeen
	if lastReview.After(now) {
		lastReview = now
	}
	return fsrs.Card{
		Due:            p.DueAt,
		Stability:      p.Stability,
		Difficulty:     p.Difficulty,
		State:          p.State,
		RemainingSteps: p.RemainingSteps,
		LastReview:     lastReview,
		Reps:           uint64(p.Correct + p.Wrong),
		Lapses:         uint64(p.Wrong),
	}
}

// InReview reports whether the row has graduated to the FSRS Review state; a
// New, Learning, or Relearning row is still being learned.
func (p Progress) InReview() bool {
	return p.State == fsrs.Review
}

// Retrievability is the probability in [0,1] that the learner recalls the item at now.
// An item that was never answered, or was reset to New, has none.
func (p Progress) Retrievability(now time.Time) float64 {
	r, err := memory.Retrievability(p.card(now), now)
	if err != nil {
		return 0
	}
	return r
}

// grade maps an answer onto an FSRS rating: Good when correct, Again otherwise.
func grade(correct bool) fsrs.Rating {
	if correct {
		return fsrs.Good
	}
	return fsrs.Again
}

// Advance returns the next Progress state after an answer, given p as it stood before.
func Advance(p Progress, correct bool, now time.Time) (Progress, error) {
	return advanceRated(p, grade(correct), now)
}

// AdvanceShadow is Advance for a shadowing self-rating. A learner judging
// their own repetition can say "hard", which a right/wrong drill answer
// cannot; "again", "hard" and "good" are the only accepted ratings.
func AdvanceShadow(p Progress, rating string, now time.Time) (Progress, error) {
	switch rating {
	case "again":
		return advanceRated(p, fsrs.Again, now)
	case "hard":
		return advanceRated(p, fsrs.Hard, now)
	case "good":
		return advanceRated(p, fsrs.Good, now)
	default:
		return Progress{}, fmt.Errorf("invalid shadow rating %q", rating)
	}
}

func advanceRated(p Progress, rating fsrs.Rating, now time.Time) (Progress, error) {
	info, err := memory.Next(p.card(now), now, rating)
	if err != nil {
		return Progress{}, fmt.Errorf("domain: advance %s %q: %w", p.ItemKind, p.ItemKey, err)
	}
	next := p
	next.State = info.Card.State
	next.Stability = info.Card.Stability
	next.Difficulty = info.Card.Difficulty
	next.RemainingSteps = info.Card.RemainingSteps
	next.DueAt = info.Card.Due
	next.LastSeen = now
	if rating != fsrs.Again {
		next.Correct++
	} else {
		next.Wrong++
	}
	return next, nil
}

// forgotten returns the full-reset state of a weak mark: a New card due immediately. Counters and
// LastSeen are left to the caller, since marking an item is not an answer.
func forgotten(p Progress, now time.Time) Progress {
	next := p
	next.State = fsrs.New
	next.Stability = 0
	next.Difficulty = 0
	next.RemainingSteps = 0
	next.DueAt = now
	return next
}
