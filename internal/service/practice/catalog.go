package practice

import "github.com/omegaatt36/nihon-go-fsrs/internal/domain"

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
	for _, w := range cat.Words {
		if domain.IsVerb(w) {
			q.Verb = NewVerbQuiz(cat.Words)
			break
		}
	}
	for _, w := range cat.Words {
		if domain.IsAdjective(w) {
			q.Adjective = NewAdjectiveQuiz(cat.Words)
			break
		}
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
