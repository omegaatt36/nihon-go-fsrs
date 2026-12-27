package practice

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type Quizzes struct {
	Kana      *Quiz
	Word      *WordQuiz
	Verb      *VerbQuiz
	Adjective *AdjectiveQuiz
	Particle  *ParticleQuiz
	Cloze     *ClozeQuiz
	Kanji     *KanjiQuiz
}

func BuildQuizzes(cat *domain.Catalog) Quizzes {
	if cat == nil {
		cat = domain.DefaultCatalog()
	}
	q := Quizzes{
		Kana: NewQuiz(domain.All, cat.KanaAudio),
	}
	if len(cat.Words) >= 4 {
		q.Word = NewWordQuiz(cat.Words)
	}
	if slices.ContainsFunc(cat.Words, domain.IsVerb) {
		q.Verb = NewVerbQuiz(cat.Words)
	}
	if slices.ContainsFunc(cat.Words, domain.IsAdjective) {
		q.Adjective = NewAdjectiveQuiz(cat.Words)
	}
	if len(cat.Particles) >= 4 {
		q.Particle = NewParticleQuiz(cat.Particles, cat.Words)
	}
	if len(cat.Cloze) >= 4 {
		q.Cloze = NewClozeQuiz(cat.Cloze, cat.Words)
	}
	q.Kanji = NewKanjiQuiz(cat.Kanji)
	return q
}

var wordLevels = []domain.WordSet{domain.SetN5, domain.SetN4, domain.SetN3, domain.SetN2, domain.SetN1, domain.SetAllWords}

func (q Quizzes) WordLevels() map[domain.WordSet][]string {
	if q.Word == nil {
		return nil
	}
	keys := make(map[domain.WordSet][]string, len(wordLevels))
	for _, set := range wordLevels {
		keys[set] = q.Word.PoolKeys(set)
	}
	return keys
}

func (q Quizzes) MockExams(kanji []domain.Kanji) *MockExamBuilder {
	if q.Word == nil {
		return nil
	}
	return NewMockExamBuilder(q.Word, q.Cloze, q.Particle, kanji)
}
