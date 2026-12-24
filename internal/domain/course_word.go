package domain

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemLessonWord tracks the lesson word drill, which asks for a course's own
// words in any study language, keyed by the word as the course spells it.
// The Japanese app drills its course words through the vocabulary drill
// instead, against the built-in word list.
const ItemLessonWord study.ItemKind = "lesson_word"

// Directions of the lesson word drill.
const (
	// LessonWordRecall shows the meaning and asks for the word that says it.
	LessonWordRecall = "meaning_to_word"
	// LessonWordListening plays the word and asks what it means. Only a word
	// learned in LessonWordRecall starts in it.
	LessonWordListening = "listening"
)
