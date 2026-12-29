package japanese

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

type Options struct {
	Quizzes        jpquiz.Quizzes
	Mnemonics      domain.WordMnemonicStore
	OwnTexts       domain.OwnTextStore
	OnyomiGuesses  domain.OnyomiGuessStore
	ReadingSources []reading.Source
}

func Parts(o Options) func(webpart.Host) webpart.Parts {
	return func(h webpart.Host) webpart.Parts {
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
		pages := append(wordPages{Host: h, mnemonics: o.Mnemonics}.pages(), texts.page(), newGrammarListPage(h), sounds.page(), examPlans{h, levels}.page())
		if builder := quizzes.MockExams(h.Catalog().Kanji); builder != nil {
			pages = append(pages, newMockExams(h, builder, drills).page())
		}
		return webpart.Parts{
			Drills: drills, Pages: pages, WordLevels: levels,
			Dictionary: reader, Shadowing: texts.shadowRound, Readable: texts.readable,
			Pronounce: speechScorer{h, reader}.score, Labels: choiceLabels, Kana: kanaTable(),
			Describe: describeKana(), Missions: missionTopics,
			Credits: []webpart.Credit{dictionaryCredit}, Feeds: feedCredits(reader),
		}
	}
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
