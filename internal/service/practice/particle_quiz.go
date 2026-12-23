package practice

import (
	"math/rand/v2"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// ParticleQuestion is a single particle fill-in-the-blank prompt. Sentence and
// Word let the result show the completed sentence, translation, and word.
type ParticleQuestion struct {
	Set      domain.WordSet
	Sentence domain.ParticleSentence
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	// Accepted is always [Answer]: a particle has exactly one correct form.
	Accepted []string
}

// ParticlePickFunc selects, from Generate's filtered pool, the index that becomes
// the correct answer (see Scheduler.ParticlePicker). Out of range falls back to random.
type ParticlePickFunc func(pool []domain.ParticleSentence) (int, error)

// FocusParticlePicker returns a ParticlePickFunc selecting the sentence whose
// ItemKey equals key, falling back to random when absent. Used by retry links.
func FocusParticlePicker(key string) ParticlePickFunc {
	return func(pool []domain.ParticleSentence) (int, error) {
		for i, s := range pool {
			if s.ItemKey() == key {
				return i, nil
			}
		}
		return -1, nil
	}
}

// ParticleQuiz generates four-choice particle fill-in-the-blank questions from the generated sentence table.
// It also holds the vocabulary table, so Sentence.Key resolves to its source word without caller wiring.
type ParticleQuiz struct {
	sentences []domain.ParticleSentence
	words     map[string]domain.Word
}

// NewParticleQuiz builds a ParticleQuiz over the given sentence table and vocabulary table.
// It panics below four sentences, matching NewWordQuiz's minimum-pool rule.
func NewParticleQuiz(sentences []domain.ParticleSentence, words []domain.Word) *ParticleQuiz {
	if len(sentences) < 4 {
		panic("particlequiz: need at least four sentences to build choices")
	}
	wordByKey := make(map[string]domain.Word, len(words))
	for _, w := range words {
		wordByKey[w.ItemKey()] = w
	}
	return &ParticleQuiz{
		sentences: sentences,
		words:     wordByKey,
	}
}

// Generate returns one randomized particle question for the requested JLPT set, with the SetAllWords
// fallback and sub-four pool widening the other quizzes use. Options come from domain.ParticleOptions minus the answer.
func (q *ParticleQuiz) Generate(set domain.WordSet, pick ...ParticlePickFunc) ParticleQuestion {
	// Only the scheduler's pickers can fail, and those go to GeneratePlanned.
	question, _, _ := q.generate(set, false, pick...)
	return question
}

// GeneratePlanned requires the picker to select an eligible answer: ok=false when it
// finds none, instead of falling back to a random item the daily plan never admitted.
func (q *ParticleQuiz) GeneratePlanned(set domain.WordSet, pick ParticlePickFunc) (ParticleQuestion, bool, error) {
	return q.generate(set, true, pick)
}

func (q *ParticleQuiz) generate(set domain.WordSet, requirePick bool, pick ...ParticlePickFunc) (ParticleQuestion, bool, error) {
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
			return ParticleQuestion{}, false, err
		}
	}
	if requirePick && (forced < 0 || forced >= len(pool)) {
		return ParticleQuestion{}, false, nil
	}

	correct := pool[resolveCorrect(len(pool), forced)]

	options := make([]string, 0, optionCount)
	answer := correct.Answer
	for _, p := range domain.ParticleOptions {
		if p == answer {
			continue
		}
		options = append(options, p)
	}
	rand.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })
	// Truncate to three distractors, then insert the answer at a random
	// position, keeping the option count at exactly optionCount.
	options = append(options[:distractorCount:distractorCount], answer)
	shuffleStrings(options)

	return ParticleQuestion{
		Set:      set,
		Sentence: correct,
		Prompt:   correct.Prompt(),
		Answer:   answer,
		Options:  options,
		Word:     q.words[correct.Key],
		Accepted: []string{answer},
	}, true, nil
}

// filterBySet returns the sentences whose source word's level belongs to s,
// matching the other drills' set filtering via WordSet.Matches.
func (q *ParticleQuiz) filterBySet(s domain.WordSet) []domain.ParticleSentence {
	out := make([]domain.ParticleSentence, 0, len(q.sentences))
	for _, p := range q.sentences {
		if s.Matches(p.Level) {
			out = append(out, p)
		}
	}
	return out
}

// PoolKeys returns the ItemKeys of the set-filtered pool, mirroring
// WordQuiz.PoolKeys, for home-card coverage and progress bars.
func (q *ParticleQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, s := range pool {
		keys[i] = s.ItemKey()
	}
	return keys
}
