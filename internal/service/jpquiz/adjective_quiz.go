package jpquiz

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type AdjectiveQuestion struct {
	Form    domain.AdjForm
	Set     domain.WordSet
	Prompt  string
	Answer  string
	Options []string
	Word    domain.Word
	Class   domain.AdjClass
}

type AdjectiveQuiz struct {
	adjectives []domain.Word
	classes    map[string]domain.AdjClass
}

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

func (q *AdjectiveQuiz) Generate(form domain.AdjForm, set domain.WordSet, pick ...practice.PickFunc[domain.Word]) AdjectiveQuestion {
	question, _, _ := q.generate(form, set, false, pick...)
	return question
}

func (q *AdjectiveQuiz) GeneratePlanned(form domain.AdjForm, set domain.WordSet, pick practice.PickFunc[domain.Word]) (AdjectiveQuestion, bool, error) {
	return q.generate(form, set, true, pick)
}

func (q *AdjectiveQuiz) generate(form domain.AdjForm, set domain.WordSet, requirePick bool, pick ...practice.PickFunc[domain.Word]) (AdjectiveQuestion, bool, error) {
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

func (q *AdjectiveQuiz) Answer(key string, form domain.AdjForm) (AdjectiveQuestion, bool) {
	for _, w := range q.adjectives {
		if w.ItemKey() == key {
			return q.question(w, form.Default(), "", false), true
		}
	}
	return AdjectiveQuestion{}, false
}

func (q *AdjectiveQuiz) PoolKeys(set domain.WordSet) []string {
	pool := filterWordsBySet(q.adjectives, set)
	keys := make([]string, len(pool))
	for i, w := range pool {
		keys[i] = w.ItemKey()
	}
	return keys
}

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
	wrong := pickFrom(traps, 1, nil)
	practice.ShuffleOptions(rest)
	wrong = pickFrom(rest, 3, wrong)
	wrong = pickFrom(traps, 3, wrong)
	options := append([]string{answer}, wrong...)
	practice.ShuffleOptions(options)
	return options
}

func adjectiveCandidates(kana string, class domain.AdjClass, form domain.AdjForm) (traps, rest []string) {
	if class == domain.AdjNa {
		b := kana
		if s, ok := strings.CutSuffix(kana, "い"); ok {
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

var adjNaAsI = map[domain.AdjForm]string{
	domain.AdjNegative:     "くない",
	domain.AdjPast:         "かった",
	domain.AdjPastNegative: "くなかった",
	domain.AdjTe:           "くて",
	domain.AdjAdverb:       "く",
	domain.AdjConditional:  "ければ",
}

var adjIRegular = adjNaAsI

var adjNaRegular = map[domain.AdjForm]string{
	domain.AdjNegative:     "じゃない",
	domain.AdjPast:         "だった",
	domain.AdjPastNegative: "じゃなかった",
	domain.AdjTe:           "で",
	domain.AdjAdverb:       "に",
	domain.AdjConditional:  "なら",
}
