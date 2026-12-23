package practice

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// AdjectiveQuestion is one adjective-conjugation multiple-choice prompt. Class lets the
// result name the い/な pattern the word follows.
type AdjectiveQuestion struct {
	Form    domain.AdjForm
	Set     domain.WordSet
	Prompt  string
	Answer  string
	Options []string
	Word    domain.Word
	Class   domain.AdjClass
}

// AdjectiveQuiz generates four-choice conjugation questions over the words
// domain.ClassifyAdjective accepts.
type AdjectiveQuiz struct {
	adjectives []domain.Word
	classes    map[string]domain.AdjClass
}

// NewAdjectiveQuiz builds an AdjectiveQuiz over the adjectives in words. It panics
// when none remain, like NewVerbQuiz.
func NewAdjectiveQuiz(words []domain.Word) *AdjectiveQuiz {
	q := &AdjectiveQuiz{classes: make(map[string]domain.AdjClass)}
	for _, w := range words {
		class, ok := domain.ClassifyAdjective(w)
		if !ok {
			continue
		}
		q.adjectives = append(q.adjectives, w)
		q.classes[w.ItemKey()] = class
	}
	if len(q.adjectives) == 0 {
		panic("adjectivequiz: need at least one adjective")
	}
	return q
}

// Generate returns one randomized question for form and set, falling back to every
// adjective when the set has none.
func (q *AdjectiveQuiz) Generate(form domain.AdjForm, set domain.WordSet, pick ...PickFunc[domain.Word]) AdjectiveQuestion {
	// Only the scheduler's pickers can fail, and those go to GeneratePlanned.
	question, _, _ := q.generate(form, set, false, pick...)
	return question
}

// GeneratePlanned requires the picker to select an eligible adjective: ok=false when it
// finds none, instead of falling back to a random item the daily plan never admitted.
func (q *AdjectiveQuiz) GeneratePlanned(form domain.AdjForm, set domain.WordSet, pick PickFunc[domain.Word]) (AdjectiveQuestion, bool, error) {
	return q.generate(form, set, true, pick)
}

func (q *AdjectiveQuiz) generate(form domain.AdjForm, set domain.WordSet, requirePick bool, pick ...PickFunc[domain.Word]) (AdjectiveQuestion, bool, error) {
	form = form.Default()
	if !set.Valid() {
		set = domain.SetAllWords
	}
	pool := filterWordsBySet(q.adjectives, set)
	if len(pool) == 0 {
		pool = q.adjectives
	}
	forced := -1
	if len(pick) > 0 && pick[0] != nil {
		var err error
		if forced, err = pick[0](pool); err != nil {
			return AdjectiveQuestion{}, false, err
		}
	}
	if requirePick && (forced < 0 || forced >= len(pool)) {
		return AdjectiveQuestion{}, false, nil
	}
	return q.question(pool[resolveCorrect(len(pool), forced)], form, set, true), true, nil
}

// question builds the prompt for w; options are left out when only the answer key is needed.
func (q *AdjectiveQuiz) question(w domain.Word, form domain.AdjForm, set domain.WordSet, withOptions bool) AdjectiveQuestion {
	class := q.classes[w.ItemKey()]
	answer := domain.ConjugateAdjective(w.Kana, class, form)
	question := AdjectiveQuestion{
		Form:   form,
		Set:    set,
		Prompt: w.Kanji,
		Answer: answer,
		Word:   w,
		Class:  class,
	}
	if withOptions {
		question.Options = adjectiveOptions(w.Kana, class, form, answer)
	}
	return question
}

// Answer returns the conjugation question about the adjective keyed by key.
func (q *AdjectiveQuiz) Answer(key string, form domain.AdjForm) (AdjectiveQuestion, bool) {
	for _, w := range q.adjectives {
		if w.ItemKey() == key {
			return q.question(w, form.Default(), "", false), true
		}
	}
	return AdjectiveQuestion{}, false
}

// PoolKeys returns the ItemKeys of the set-filtered pool, without Generate's
// widening fallback, so the size reflects the caller's set choice.
func (q *AdjectiveQuiz) PoolKeys(set domain.WordSet) []string {
	pool := filterWordsBySet(q.adjectives, set)
	keys := make([]string, len(pool))
	for i, w := range pool {
		keys[i] = w.ItemKey()
	}
	return keys
}

// adjectiveOptions builds three wrong answers from the mistakes learners make with form:
// the other class's endings first (きれくない for きれい, たかいじゃない for たかい), then
// near-miss endings of the right class. Correct alternatives never appear as wrong.
func adjectiveOptions(kana string, class domain.AdjClass, form domain.AdjForm, answer string) []string {
	traps, rest := adjectiveCandidates(kana, class, form)
	excluded := map[string]bool{answer: true}
	for _, alt := range domain.AdjAlternatives(kana, class, form) {
		excluded[alt] = true
	}
	pickFrom := func(list []string, n int, out []string) []string {
		for _, c := range list {
			if len(out) >= n {
				break
			}
			if !excluded[c] {
				out = append(out, c)
				excluded[c] = true
			}
		}
		return out
	}
	// At most one trap keeps the options varied; the rest come from the shuffled near misses.
	wrong := pickFrom(traps, 1, nil)
	shuffleStrings(rest)
	wrong = pickFrom(rest, 3, wrong)
	wrong = pickFrom(traps, 3, wrong)
	options := append([]string{answer}, wrong...)
	shuffleStrings(options)
	return options
}

// adjectiveCandidates returns the trap distractors (the other class's rule, or the
// regular rule on いい) and the remaining near misses for form.
func adjectiveCandidates(kana string, class domain.AdjClass, form domain.AdjForm) (traps, rest []string) {
	if class == domain.AdjNa {
		b := kana
		if s, ok := strings.CutSuffix(kana, "い"); ok {
			// きれい and きらい look like い-adjectives, so their い-pattern miss is the trap.
			traps = append(traps, domain.ConjugateAdjective(s+"い", domain.AdjI, form))
		}
		traps = append(traps, b+adjNaAsI[form])
		switch form {
		case domain.AdjNegative:
			rest = []string{b + "なじゃない", b + "ない", b + "なくない", b + "だじゃない"}
		case domain.AdjPast:
			rest = []string{b + "なだった", b + "なかった", b + "だかった", b + "じゃなかった"}
		case domain.AdjPastNegative:
			rest = []string{b + "じゃないだった", b + "なかった", b + "なじゃなかった", b + "だった"}
		case domain.AdjTe:
			rest = []string{b + "て", b + "なで", b + "だで", b + "に"}
		case domain.AdjAdverb:
			rest = []string{b + "な", b + "で", b + "なに", b + "だに"}
		case domain.AdjConditional:
			rest = []string{b + "だければ", b + "だれば", b + "れば", b + "なければ"}
		}
		return traps, rest
	}

	s := domain.AdjStem(kana, class)
	plain := strings.TrimSuffix(kana, "い")
	if plain != s {
		// いい: the regular rule gives いくない, the classic miss.
		traps = append(traps, plain+adjIRegular[form])
	}
	traps = append(traps, kana+adjNaRegular[form])
	switch form {
	case domain.AdjNegative:
		rest = []string{kana + "くない", s + "かくない", kana + "ない", s + "くじゃない"}
	case domain.AdjPast:
		rest = []string{kana + "かった", s + "くかった", s + "った", s + "くだった"}
	case domain.AdjPastNegative:
		rest = []string{kana + "くなかった", s + "くないだった", s + "かったない", s + "かなかった"}
	case domain.AdjTe:
		rest = []string{kana + "て", s + "て", s + "かって", s + "くで"}
	case domain.AdjAdverb:
		rest = []string{s + "に", kana + "く", s + "くに", kana + "に"}
	case domain.AdjConditional:
		rest = []string{kana + "ければ", s + "けば", s + "かれば", s + "くれば"}
	}
	return traps, rest
}

// adjNaAsI is the い-adjective ending a learner wrongly puts on a な-adjective (しずかくない).
var adjNaAsI = map[domain.AdjForm]string{
	domain.AdjNegative:     "くない",
	domain.AdjPast:         "かった",
	domain.AdjPastNegative: "くなかった",
	domain.AdjTe:           "くて",
	domain.AdjAdverb:       "く",
	domain.AdjConditional:  "ければ",
}

// adjIRegular is the regular い-adjective ending, which いい does not take.
var adjIRegular = adjNaAsI

// adjNaRegular is the な-adjective ending a learner wrongly puts on an い-adjective (たかいじゃない).
var adjNaRegular = map[domain.AdjForm]string{
	domain.AdjNegative:     "じゃない",
	domain.AdjPast:         "だった",
	domain.AdjPastNegative: "じゃなかった",
	domain.AdjTe:           "で",
	domain.AdjAdverb:       "に",
	domain.AdjConditional:  "なら",
}
