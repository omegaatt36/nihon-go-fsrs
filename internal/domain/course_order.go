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
		if jpcourse.InOrderVocabulary(string(w.Level), w.Kanji) {
			out[w.Kanji] = true
		}
	}
	return out
}
