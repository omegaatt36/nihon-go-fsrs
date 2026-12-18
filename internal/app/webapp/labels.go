package webapp

import (
	"encoding/json"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// kindTitle is the learner-facing name of a drill, shared by every screen that lists drills.
func kindTitle(kind domain.ItemKind) string {
	switch kind {
	case domain.ItemVocab:
		return "單字"
	case domain.ItemVerb:
		return "動詞"
	case domain.ItemAdjective:
		return "形容詞"
	case domain.ItemParticle:
		return "助詞"
	case domain.ItemCloze:
		return "例句"
	case domain.ItemSentence:
		return "課本句子"
	case domain.ItemGrammar:
		return "文法"
	case domain.ItemOrder:
		return "排語序"
	case domain.ItemCounter:
		return "數字量詞"
	case domain.ItemKanji:
		return "漢字"
	default:
		return "五十音"
	}
}

// appLabelsTable is the single source of the label strings the frontend bootstrap
// response carries. Map keys are the client-facing enum strings.
var appLabelsTable = map[string]any{
	"mode": map[domain.Mode]string{
		domain.ModeHiragana: domain.ModeHiragana.Label(),
		domain.ModeKatakana: domain.ModeKatakana.Label(),
	},
	"direction": map[domain.Direction]string{
		domain.DirectionForward:   domain.DirectionForward.Label(),
		domain.DirectionReverse:   domain.DirectionReverse.Label(),
		domain.DirectionListening: domain.DirectionListening.Label(),
		domain.DirectionWriting:   domain.DirectionWriting.Label(),
	},
	"set": map[domain.KanaSet]string{
		domain.SetSeion:   domain.SetSeion.Label(),
		domain.SetDakuon:  domain.SetDakuon.Label(),
		domain.SetYoon:    domain.SetYoon.Label(),
		domain.SetGaikoku: domain.SetGaikoku.Label(),
		domain.SetAll:     domain.SetAll.Label(),
	},
	"vdir": map[domain.WordDirection]string{
		domain.WordKanjiReading:   domain.WordKanjiReading.Label(),
		domain.WordReadingMeaning: domain.WordReadingMeaning.Label(),
		domain.WordMeaningReading: domain.WordMeaningReading.Label(),
		domain.WordListening:      domain.WordListening.Label(),
		domain.WordListeningWord:  domain.WordListeningWord.Label(),
		domain.WordByShape:        domain.WordByShape.Label(),
	},
	"vset": map[domain.WordSet]string{
		domain.SetN5:       domain.SetN5.Label(),
		domain.SetN4:       domain.SetN4.Label(),
		domain.SetN3:       domain.SetN3.Label(),
		domain.SetN2:       domain.SetN2.Label(),
		domain.SetN1:       domain.SetN1.Label(),
		domain.SetAllWords: domain.SetAllWords.Label(),
	},
	// The verb set axis reuses domain.WordSet, so "vset" above already covers it.
	"vbform": map[domain.VerbForm]string{
		domain.FormMasu:        domain.FormMasu.Label(),
		domain.FormTe:          domain.FormTe.Label(),
		domain.FormTa:          domain.FormTa.Label(),
		domain.FormNai:         domain.FormNai.Label(),
		domain.FormPotential:   domain.FormPotential.Label(),
		domain.FormVolitional:  domain.FormVolitional.Label(),
		domain.FormConditional: domain.FormConditional.Label(),
		domain.FormPassive:     domain.FormPassive.Label(),
		domain.FormCausative:   domain.FormCausative.Label(),
	},
	"adjform": map[domain.AdjForm]string{
		domain.AdjNegative:     domain.AdjNegative.Label(),
		domain.AdjPast:         domain.AdjPast.Label(),
		domain.AdjPastNegative: domain.AdjPastNegative.Label(),
		domain.AdjTe:           domain.AdjTe.Label(),
		domain.AdjAdverb:       domain.AdjAdverb.Label(),
		domain.AdjConditional:  domain.AdjConditional.Label(),
	},
	"cgroup": map[domain.CounterGroup]string{
		domain.CounterAllGroups: domain.CounterAllGroups.Label(),
		domain.CounterThings:    domain.CounterThings.Label(),
		domain.CounterTime:      domain.CounterTime.Label(),
		domain.CounterNumbers:   domain.CounterNumbers.Label(),
	},
	"kdir": map[domain.KanjiDirection]string{
		domain.KanjiRead:  domain.KanjiRead.Label(),
		domain.KanjiPick:  domain.KanjiPick.Label(),
		domain.KanjiWrite: domain.KanjiWrite.Label(),
	},
	// Shared interface labels.
	"ui": map[string]string{
		"kana":             kindTitle(domain.ItemKana),
		"vocab":            kindTitle(domain.ItemVocab),
		"verb":             kindTitle(domain.ItemVerb),
		"adjective":        kindTitle(domain.ItemAdjective),
		"particle":         kindTitle(domain.ItemParticle),
		"cloze":            kindTitle(domain.ItemCloze),
		"sentence":         kindTitle(domain.ItemSentence),
		"grammar":          kindTitle(domain.ItemGrammar),
		"order":            kindTitle(domain.ItemOrder),
		"counter":          kindTitle(domain.ItemCounter),
		"kanji":            kindTitle(domain.ItemKanji),
		"inputTag":         " · 輸入",
		"questions":        "題",
		"streak":           "連對",
		"sessionEnd":       "結束本回合 →",
		"netError":         "連線發生錯誤，請再試一次。",
		"verdictCorrect":   "答對了",
		"verdictIncorrect": "答錯了",
	},
}

// kanaJSONOnce is the romaji-to-kana table the bootstrap envelope carries.
// Sokuon, n, and chōonpu rules live in JS; the gojuon table does not encode allophones.
var kanaJSONOnce = kanaJSONString()

func kanaJSONString() []byte {
	entries := make([]map[string]string, 0, len(domain.All))
	for _, k := range domain.All {
		// Gaikoku entries are katakana-only; emitting them would output katakana glyphs
		// in hiragana mode.
		if k.Kind == domain.KindGaikoku {
			continue
		}
		entries = append(entries, map[string]string{
			"h": k.Hiragana,
			"k": k.Katakana,
			"r": k.Romaji,
		})
	}
	b, err := json.Marshal(entries)
	if err != nil {
		panic("webapp: marshal kana table: " + err.Error())
	}
	return b
}
