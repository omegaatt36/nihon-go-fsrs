package japanese

import (
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func speech(catalog *domain.Catalog) webpart.Speech {
	return webpart.Speech{
		ToWord:    string(domain.WordMeaningReading),
		ToMeaning: string(domain.WordReadingMeaning),
		Label:     domain.WordKeyLabel,
		Says:      domain.SaysWord,
		Ruby: func(text, reading string) []language.RubySegment {
			segs, ok := domain.Furigana(text, reading)
			if !ok {
				return nil
			}
			return segs
		},
		CheckAttempt: func(it live.ReviewItem, turns []live.Turn) live.ReviewItem {
			word, found := catalog.FindWord(it.Item.Key)
			if !found {
				it.Outcome = live.Unclear
				return it
			}
			return domain.CheckLiveAttempt(it, turns, word)
		},
		CheckCorrections: domain.CheckLiveCorrections,
	}
}

func digest(words []domain.Word) practice.DigestOptions {
	o := practice.DigestOptions{
		Words: make([]practice.Word, 0, len(words)), WordKind: domain.ItemVocab,
		Describe: describeKana(), Topics: missionTopics,
	}
	for _, dir := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordMeaningReading, domain.WordListening, domain.WordListeningWord} {
		o.WordDirections = append(o.WordDirections, string(dir))
	}
	for _, w := range words {
		text := w.Kana
		if w.Kanji != w.Kana {
			text = w.Kanji + "（" + w.Kana + "）"
		}
		o.Words = append(o.Words, practice.Word{Key: w.ItemKey(), Text: text, Spelling: w.Kanji, Meaning: w.English})
	}
	return o
}

func mistakePattern(m learner.Mistake) (webpart.MistakePattern, bool) {
	if slip, ok := domain.ReadingSlipOf(m.Expected, m.Picked); ok {
		return webpart.MistakePattern{Name: string(slip)}, true
	}
	switch m.Kind {
	case domain.ItemParticle:
		pair := []string{strings.TrimSpace(m.Expected), strings.TrimSpace(m.Picked)}
		if pair[1] == "" {
			return webpart.MistakePattern{}, false
		}
		slices.Sort(pair)
		return webpart.MistakePattern{Name: "particle", Detail: pair[0] + "・" + pair[1], PerKind: true}, true
	case domain.ItemVerb, domain.ItemAdjective:
		return webpart.MistakePattern{Name: "form", Detail: m.Direction, PerKind: true}, true
	}
	return webpart.MistakePattern{}, false
}
