package jpquiz

import (
	"math/rand/v2"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type ClozeQuestion struct {
	Set      domain.WordSet
	Sentence domain.ClozeSentence
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	Accepted []string
}

type ClozeQuiz struct {
	sentences []domain.ClozeSentence
	words     map[string]domain.Word
	forms     map[domain.JLPTLevel]clozeForms
}

type clozeForms struct {
	kanji []clozeForm
	kana  []clozeForm
}

type clozeForm struct {
	text  string
	morae int
}

func NewClozeQuiz(sentences []domain.ClozeSentence, words []domain.Word) *ClozeQuiz {
	if len(sentences) < 4 {
		panic("clozequiz: need at least four sentences to build choices")
	}
	wordByKey := make(map[string]domain.Word, len(words))
	forms := make(map[domain.JLPTLevel]clozeForms)
	for _, w := range words {
		wordByKey[w.ItemKey()] = w
		f := forms[w.Level]
		if w.Kanji != "" {
			f.kanji = append(f.kanji, clozeForm{text: w.Kanji, morae: len(domain.Morae(w.Kana))})
		}
		if w.Kana != "" {
			f.kana = append(f.kana, clozeForm{text: w.Kana, morae: len(domain.Morae(w.Kana))})
		}
		forms[w.Level] = f
	}
	return &ClozeQuiz{sentences: sentences, words: wordByKey, forms: forms}
}

func (q *ClozeQuiz) Generate(set domain.WordSet, pick ...practice.PickFunc[domain.ClozeSentence]) ClozeQuestion {
	question, _, _ := q.generate(set, false, pick...)
	return question
}

func (q *ClozeQuiz) GeneratePlanned(set domain.WordSet, pick practice.PickFunc[domain.ClozeSentence]) (ClozeQuestion, bool, error) {
	return q.generate(set, true, pick)
}

func (q *ClozeQuiz) generate(set domain.WordSet, requirePick bool, pick ...practice.PickFunc[domain.ClozeSentence]) (ClozeQuestion, bool, error) {
	if !set.Valid() {
		set = domain.SetAllWords
	}
	pool := q.filterBySet(set)
	if len(pool) < 4 {
		pool = q.sentences
	}

	forced := -1
	if len(pick) > 0 && pick[0] != nil {
		var err error
		if forced, err = pick[0](pool); err != nil {
			return ClozeQuestion{}, false, err
		}
	}
	if requirePick && (forced < 0 || forced >= len(pool)) {
		return ClozeQuestion{}, false, nil
	}

	correct := pool[resolveCorrect(len(pool), forced)]
	answer := correct.Answer

	options := q.distractors(correct)
	if len(options) < practice.DistractorCount {
		return ClozeQuestion{}, false, nil
	}
	options = append(options[:practice.DistractorCount:practice.DistractorCount], answer)
	practice.ShuffleOptions(options)

	return ClozeQuestion{
		Set:      set,
		Sentence: correct,
		Prompt:   correct.Prompt(),
		Answer:   answer,
		Options:  options,
		Word:     q.words[correct.Key],
		Accepted: clozeAccepted(answer, q.words[correct.Key]),
	}, true, nil
}

func clozeAccepted(answer string, word domain.Word) []string {
	accepted := []string{answer}
	if answer == word.Kanji && word.Kana != "" && word.Kana != answer {
		accepted = append(accepted, word.Kana)
	}
	return accepted
}

func (q *ClozeQuiz) distractors(s domain.ClozeSentence) []string {
	pool := q.forms[s.Level]
	candidates := pool.kanji
	if !s.KanjiBlank {
		candidates = pool.kana
	}

	answerMorae := 0
	if w, ok := q.words[s.Key]; ok {
		answerMorae = len(domain.Morae(w.Kana))
	}

	out := make([]string, 0, practice.DistractorCount)
	seen := map[string]struct{}{s.Answer: {}}
	add := func(f clozeForm) bool {
		if _, dup := seen[f.text]; dup {
			return false
		}
		seen[f.text] = struct{}{}
		out = append(out, f.text)
		return len(out) >= practice.DistractorCount
	}

	similar, plain := splitSimilar(candidates, answerMorae)
	for _, f := range similar {
		if add(f) {
			return out
		}
	}
	for _, f := range plain {
		if add(f) {
			return out
		}
	}
	for level, all := range q.forms {
		if level == s.Level {
			continue
		}
		for _, f := range allCandidates(all, s.KanjiBlank) {
			if add(f) {
				return out
			}
		}
	}
	return out
}

func allCandidates(f clozeForms, kanjiBlank bool) []clozeForm {
	primary, secondary := f.kana, f.kanji
	if kanjiBlank {
		primary, secondary = f.kanji, f.kana
	}
	first := append(primary[:0:0], primary...)
	second := append(secondary[:0:0], secondary...)
	rand.Shuffle(len(first), func(i, j int) { first[i], first[j] = first[j], first[i] })
	rand.Shuffle(len(second), func(i, j int) { second[i], second[j] = second[j], second[i] })
	return append(first, second...)
}

func splitSimilar(candidates []clozeForm, answerMorae int) (similar, plain []clozeForm) {
	for _, f := range candidates {
		diff := answerMorae - f.morae
		if diff >= -1 && diff <= 1 {
			similar = append(similar, f)
		} else {
			plain = append(plain, f)
		}
	}
	rand.Shuffle(len(similar), func(i, j int) { similar[i], similar[j] = similar[j], similar[i] })
	rand.Shuffle(len(plain), func(i, j int) { plain[i], plain[j] = plain[j], plain[i] })
	return similar, plain
}

func (q *ClozeQuiz) filterBySet(s domain.WordSet) []domain.ClozeSentence {
	out := make([]domain.ClozeSentence, 0, len(q.sentences))
	for _, c := range q.sentences {
		if s.Matches(c.Level) {
			out = append(out, c)
		}
	}
	return out
}

func (q *ClozeQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, s := range pool {
		keys[i] = s.ItemKey()
	}
	return keys
}
