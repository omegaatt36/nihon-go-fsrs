package practice

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Quizzes groups the catalog-backed practice engines built for a server.
// Any field whose catalog pool falls below its minimum requirement is nil,
// letting the web layer disable that drill cleanly.
type Quizzes struct {
	Kana      *Quiz
	Word      *WordQuiz
	Verb      *VerbQuiz
	Adjective *AdjectiveQuiz
	Particle  *ParticleQuiz
	Cloze     *ClozeQuiz
	// Kanji is nil when fewer than four kanji have a reading.
	Kanji *KanjiQuiz
}

// BuildQuizzes constructs all available drills from cat without panicking on
// sparse or absent optional pools.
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

// wordLevels are the sets whose progress the pages count.
var wordLevels = []domain.WordSet{domain.SetN5, domain.SetN4, domain.SetN3, domain.SetN2, domain.SetN1, domain.SetAllWords}

// WordLevels lists the item keys of the word drill by JLPT level; nil without one.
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

// MockExams builds mock tests over q and kanji; nil without a word drill, which
// a test cannot do without.
func (q Quizzes) MockExams(kanji []domain.Kanji) *MockExamBuilder {
	if q.Word == nil {
		return nil
	}
	return NewMockExamBuilder(q.Word, q.Cloze, q.Particle, kanji)
}

// Disabled lists the drill kinds q cannot serve because their engine is nil.
// Course drills are not listed: whether a learner reached them is decided
// per learner, not per catalog.
func (q Quizzes) Disabled() []study.ItemKind {
	off := map[study.ItemKind]bool{
		domain.ItemVocab:     q.Word == nil,
		domain.ItemVerb:      q.Verb == nil,
		domain.ItemAdjective: q.Adjective == nil,
		domain.ItemParticle:  q.Particle == nil,
		domain.ItemCloze:     q.Cloze == nil,
		domain.ItemKanji:     q.Kanji == nil,
	}
	var kinds []study.ItemKind
	for _, kind := range domain.ItemKinds {
		if off[kind] {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}
