package practice

import (
	"math/rand/v2"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// ClozeQuestion is a single example-sentence fill-in-the-blank prompt.
// Sentence and Word let the result show the completed sentence,
// translation, and full word record.
type ClozeQuestion struct {
	Set      domain.WordSet
	Sentence domain.ClozeSentence
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	// Accepted lists every typed answer that scores correct: the blanked form,
	// plus the reading when the blank is written in kanji.
	Accepted []string
}

// ClozePickFunc selects, from Generate's filtered pool, the index that becomes
// the correct answer (see Scheduler.ClozePicker). Out of range falls back to random.
type ClozePickFunc func(pool []domain.ClozeSentence) (int, error)

// FocusClozePicker returns a ClozePickFunc selecting the sentence whose
// ItemKey equals key, falling back to random when absent. Used by retry links.
func FocusClozePicker(key string) ClozePickFunc {
	return func(pool []domain.ClozeSentence) (int, error) {
		for i, s := range pool {
			if s.ItemKey() == key {
				return i, nil
			}
		}
		return -1, nil
	}
}

// ClozeQuiz generates four-choice example-sentence cloze questions from the
// generated sentence table. It also holds the vocabulary table so Sentence.Key
// resolves to its source word and distractors come from real headwords.
type ClozeQuiz struct {
	sentences []domain.ClozeSentence
	words     map[string]domain.Word
	// forms caches per-level distractor pools for both scripts, built once at
	// construction since the vocab table never changes at runtime.
	forms map[domain.JLPTLevel]clozeForms
}

// clozeForms is one level's distractor pool: headword spellings paired with
// their reading's morae, so selection can close the count-the-morae shortcut.
type clozeForms struct {
	kanji []clozeForm
	kana  []clozeForm
}

type clozeForm struct {
	text  string
	morae int
}

// NewClozeQuiz builds a ClozeQuiz over the given sentence table and vocabulary
// table. It panics below four sentences, matching the other quizzes' minimum-pool rule.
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

// Generate returns one randomized cloze question for the requested JLPT set, with the SetAllWords
// fallback and sub-four pool widening the other quizzes use. Distractors are
// same-level headwords rendered in the blanked form's script, biased toward
// readings within one mora of the answer's (see similarClozeForms).
func (q *ClozeQuiz) Generate(set domain.WordSet, pick ...ClozePickFunc) ClozeQuestion {
	// Only the scheduler's pickers can fail, and those go to GeneratePlanned.
	question, _, _ := q.generate(set, false, pick...)
	return question
}

// GeneratePlanned requires the picker to select an eligible answer: ok=false when it
// finds none, instead of falling back to a random item the daily plan never admitted.
func (q *ClozeQuiz) GeneratePlanned(set domain.WordSet, pick ClozePickFunc) (ClozeQuestion, bool, error) {
	return q.generate(set, true, pick)
}

func (q *ClozeQuiz) generate(set domain.WordSet, requirePick bool, pick ...ClozePickFunc) (ClozeQuestion, bool, error) {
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
	if len(options) < distractorCount {
		return ClozeQuestion{}, false, nil
	}
	options = append(options[:distractorCount:distractorCount], answer)
	shuffleStrings(options)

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

// distractors returns shuffled distinct option texts for the blanked form,
// preferring same-level readings within one mora of the answer's and topping up
// from the whole level when the tight tier runs short.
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

	out := make([]string, 0, distractorCount)
	seen := map[string]struct{}{s.Answer: {}}
	add := func(f clozeForm) bool {
		if _, dup := seen[f.text]; dup {
			return false
		}
		seen[f.text] = struct{}{}
		out = append(out, f.text)
		return len(out) >= distractorCount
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
	// Same level exhausted (tiny band or heavy duplicates): fall through to
	// every level rather than emit fewer than three distractors.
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

// allCandidates merges a level's script-specific pool with the other script's,
// so a cross-level top-up can still fill either blank style.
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

// splitSimilar partitions candidates into readings within one mora of the
// answer's (shuffled first tier) and the rest (shuffled second tier).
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

// filterBySet returns the sentences whose source word's level belongs to s,
// matching the other drills' set filtering via WordSet.Matches.
func (q *ClozeQuiz) filterBySet(s domain.WordSet) []domain.ClozeSentence {
	out := make([]domain.ClozeSentence, 0, len(q.sentences))
	for _, c := range q.sentences {
		if s.Matches(c.Level) {
			out = append(out, c)
		}
	}
	return out
}

// PoolKeys returns the ItemKeys of the set-filtered pool, mirroring
// ParticleQuiz.PoolKeys, for home-card coverage and progress bars.
func (q *ClozeQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, s := range pool {
		keys[i] = s.ItemKey()
	}
	return keys
}
