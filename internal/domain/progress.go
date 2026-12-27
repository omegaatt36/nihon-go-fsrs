package domain

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	ItemKana   study.ItemKind = "kana"
	ItemShadow study.ItemKind = "shadow"
	ItemVocab  study.ItemKind = "vocab"
	ItemVerb   study.ItemKind = "verb"
)

var ItemKinds = append(slices.Clone(JapaneseDrills), ItemLessonWord)

var JapaneseDrills = []study.ItemKind{ItemKana, ItemVocab, ItemVerb, ItemAdjective, ItemParticle, ItemCloze, ItemSentence, ItemGrammar, ItemOrder, ItemCounter, ItemKanji, ItemOnyomi}

func DrillDue(counts map[study.ItemKind]int) int {
	total := 0
	for kind, n := range counts {
		if kind != ItemShadow {
			total += n
		}
	}
	return total
}
