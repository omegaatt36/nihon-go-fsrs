// Package japanese holds the drills only a server that teaches Japanese offers:
// kana, words, conjugation, particles, counters and kanji. It plugs into the
// web app through webpart.
package japanese

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// Parts returns what builds the Japanese parts of a web app over quizzes. A nil
// quiz leaves its drill out of the pages, and without a word quiz there is no
// mock test.
func Parts(quizzes practice.Quizzes) func(webpart.Host) webpart.Parts {
	return func(h webpart.Host) webpart.Parts {
		drills := []webpart.Drill{
			newKanaDrill(h, quizzes.Kana),
			newVocabDrill(h, quizzes.Word),
			newVerbDrill(h, quizzes.Verb),
			newAdjectiveDrill(h, quizzes.Adjective),
			newParticleDrill(h, quizzes.Particle),
			newClozeDrill(h, quizzes.Cloze),
			newGrammarDrill(h),
			newOrderDrill(h),
			newCounterDrill(h),
			newKanjiDrill(h, quizzes.Kanji),
		}
		pages := []webpart.Page{newGrammarListPage(h)}
		if builder := quizzes.MockExams(h.Catalog().Kanji); builder != nil {
			pages = append(pages, newMockExams(h, builder, drills).page())
		}
		return webpart.Parts{Drills: drills, Pages: pages, WordLevels: quizzes.WordLevels()}
	}
}

// wordKeyLabel renders a word drill's "Kanji\tKana" key as Kanji（Kana）.
func wordKeyLabel(key string) string {
	kanji, kana, ok := strings.Cut(key, "\t")
	if !ok {
		return key
	}
	return kanji + "（" + kana + "）"
}

// headwordRuby gives a drill's correct answer its reading as ruby when the
// answer is the word written in kanji; nil for any other answer, such as a
// meaning or a kana reading.
func headwordRuby(answer string, w domain.Word) []domain.RubySegment {
	if answer != w.Kanji || w.Kanji == w.Kana {
		return nil
	}
	segs, ok := domain.Furigana(w.Kanji, w.Kana)
	if !ok {
		return nil
	}
	return segs
}
