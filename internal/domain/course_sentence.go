package domain

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemSentence tracks the textbook sentence drill, keyed by the sentence's
// Japanese text, so a sentence keeps its progress across re-imports.
const ItemSentence study.ItemKind = "sentence"

// Directions of the sentence drill.
const (
	// SentenceCompose shows the translation and asks for the sentence that
	// says it.
	SentenceCompose = "zh_ja"
	// SentenceListening plays the sentence and asks what it means. Only a
	// sentence learned in SentenceCompose starts in it, and a lesson counts as
	// understood by SentenceCompose alone, so starting to listen never undoes
	// a finished lesson.
	SentenceListening = "listening"
	// SentenceMixed asks for either of the two. It names a round, never a card.
	SentenceMixed = "mixed"
)
