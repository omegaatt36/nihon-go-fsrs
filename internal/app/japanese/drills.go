package japanese

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

type Options struct {
	Catalog        *domain.Catalog
	Quizzes        jpquiz.Quizzes
	Mnemonics      learner.MnemonicStore
	OwnTexts       learner.OwnTextStore
	OnyomiGuesses  domain.OnyomiGuessStore
	ReadingSources []reading.Source
}

func Parts(o Options) func(webpart.Host) webpart.Parts {
	if o.Catalog == nil {
		o.Catalog = domain.DefaultCatalog()
	}
	return func(app webpart.Host) webpart.Parts {
		h := host{app, o.Catalog}
		quizzes := o.Quizzes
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
		sounds := onyomiParts{h, o.OnyomiGuesses}
		drills = append(drills, sounds.drill())
		reader := reading.New(o.ReadingSources...)
		texts := newReadingPages(h, reader, o.OwnTexts)
		levels := quizzes.WordLevels()
		pages := append(wordPages{host: h, mnemonics: wordMnemonics(h, o.Mnemonics)}.pages(), texts.page(), newGrammarListPage(h), sounds.page(), examPlans{h, levels}.page())
		if builder := quizzes.MockExams(h.catalog.Kanji); builder != nil {
			pages = append(pages, newMockExams(h, builder, drills).page())
		}
		return webpart.Parts{
			Drills: drills, Pages: pages, WordLevels: jlptLevels(levels),
			Dictionary: reader, Shadowing: texts.shadowRound, Readable: texts.readable,
			Pronounce: speechScorer{h, reader}.score, Labels: choiceLabels, Kana: kanaTable(),
			Digest: digest(o.Catalog.Words), Speech: speech(o.Catalog), KeyText: domain.ItemKeyText, Mistake: mistakePattern,
			Textbook: textbook(o.Catalog), Contents: contents(o.Catalog),
			Credits: []webpart.Credit{dictionaryCredit}, Feeds: feedCredits(reader),
		}
	}
}

func jlptLevels(keys map[domain.WordSet][]string) []webpart.WordLevel {
	var levels []webpart.WordLevel
	for _, set := range []domain.WordSet{domain.SetN5, domain.SetN4, domain.SetN3, domain.SetN2, domain.SetN1} {
		levels = append(levels, webpart.WordLevel{ID: string(set), Label: set.Label(), Tracked: set == domain.SetN5 || set == domain.SetN4, Keys: keys[set]})
	}
	return levels
}

func wordKeyLabel(key string) string {
	kanji, kana, ok := strings.Cut(key, "\t")
	if !ok {
		return key
	}
	return kanji + "（" + kana + "）"
}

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
