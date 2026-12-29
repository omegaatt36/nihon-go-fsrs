package jpquiz

import (
	"math/rand/v2"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type ParticleQuestion struct {
	Set      domain.WordSet
	Sentence domain.ParticleSentence
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	Accepted []string
}

type ParticleQuiz struct {
	sentences []domain.ParticleSentence
	words     map[string]domain.Word
}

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

func (q *ParticleQuiz) Generate(set domain.WordSet, pick ...practice.PickFunc[domain.ParticleSentence]) ParticleQuestion {
	question, _, _ := q.generate(set, false, pick...)
	return question
}

func (q *ParticleQuiz) GeneratePlanned(set domain.WordSet, pick practice.PickFunc[domain.ParticleSentence]) (ParticleQuestion, bool, error) {
	return q.generate(set, true, pick)
}

func (q *ParticleQuiz) generate(set domain.WordSet, requirePick bool, pick ...practice.PickFunc[domain.ParticleSentence]) (ParticleQuestion, bool, error) {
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

	options := make([]string, 0, practice.OptionCount)
	answer := correct.Answer
	for _, p := range domain.ParticleOptions {
		if p == answer {
			continue
		}
		options = append(options, p)
	}
	rand.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })
	options = append(options[:practice.DistractorCount:practice.DistractorCount], answer)
	practice.ShuffleOptions(options)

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

func (q *ParticleQuiz) filterBySet(s domain.WordSet) []domain.ParticleSentence {
	out := make([]domain.ParticleSentence, 0, len(q.sentences))
	for _, p := range q.sentences {
		if s.Matches(p.Level) {
			out = append(out, p)
		}
	}
	return out
}

func (q *ParticleQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.filterBySet(set)
	keys := make([]string, len(pool))
	for i, s := range pool {
		keys[i] = s.ItemKey()
	}
	return keys
}
