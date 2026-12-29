package japanese

import "github.com/omegaatt36/nihon-go-fsrs/internal/domain"

var choiceLabels = map[string]any{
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
}

func kanaTable() []map[string]string {
	entries := make([]map[string]string, 0, len(domain.All))
	for _, k := range domain.All {
		if k.Kind == domain.KindGaikoku {
			continue
		}
		entries = append(entries, map[string]string{"h": k.Hiragana, "k": k.Katakana, "r": k.Romaji})
	}
	return entries
}
