package domain

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

const ItemOrder study.ItemKind = "order"

const OrderArrange = "arrange"

func OrderVocabulary(words []Word) map[string]bool {
	out := make(map[string]bool)
	for _, w := range words {
		if w.Level == LevelN5 && w.Kanji != "" && len([]rune(w.Kanji)) > 2 && jpcourse.IsKanaWord(w.Kanji) {
			out[w.Kanji] = true
		}
	}
	return out
}
