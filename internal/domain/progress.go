package domain

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	// ItemKana tracks a kana glyph, keyed by Kana.ItemKey.
	ItemKana study.ItemKind = "kana"
	// ItemShadow is reviewed in the reader, outside the mixed quiz pool.
	ItemShadow study.ItemKind = "shadow"
	// ItemVocab tracks a vocabulary word, keyed by Word.ItemKey.
	ItemVocab study.ItemKind = "vocab"
	// ItemVerb tracks a verb-conjugation drill item, keyed by Word.ItemKey
	// like ItemVocab. The separate kind keeps it out of vocabulary's memory state.
	ItemVerb study.ItemKind = "verb"
)

// ItemKinds lists every built-in drill's kind, in the order the learner sees them.
var ItemKinds = append(slices.Clone(JapaneseDrills), ItemLessonWord)

// JapaneseDrills are the drills the Japanese app offers. It drills course
// words through the vocabulary drill, so the lesson word drill is not one.
var JapaneseDrills = []study.ItemKind{ItemKana, ItemVocab, ItemVerb, ItemAdjective, ItemParticle, ItemCloze, ItemSentence, ItemGrammar, ItemOrder, ItemCounter, ItemKanji, ItemOnyomi}

// DrillDue totals the due counts of every drill, those an app brought itself
// included. Shadow cards are left out because only the reader presents them,
// so counting them as reviews would promise a review the mixed queue cannot
// start.
func DrillDue(counts map[study.ItemKind]int) int {
	total := 0
	for kind, n := range counts {
		if kind != ItemShadow {
			total += n
		}
	}
	return total
}
