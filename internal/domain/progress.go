package domain

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	ItemKana  study.ItemKind = "kana"
	ItemVocab study.ItemKind = "vocab"
	ItemVerb  study.ItemKind = "verb"
)

var ItemKinds = append(slices.Clone(JapaneseDrills), ItemLessonWord, ItemLessonCloze)

var JapaneseDrills = []study.ItemKind{ItemKana, ItemVocab, ItemVerb, ItemAdjective, ItemParticle, ItemCloze, ItemSentence, ItemGrammar, ItemOrder, ItemCounter, ItemKanji, ItemOnyomi}
