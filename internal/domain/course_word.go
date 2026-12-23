package domain

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemLessonWord tracks the lesson word drill, which asks for a course's own
// words in any study language, keyed by the word as the course spells it.
// The Japanese app drills its course words through the vocabulary drill
// instead, against the built-in word list.
const ItemLessonWord study.ItemKind = "lesson_word"

// LessonWordRecall is the lesson word drill's single direction: read the
// meaning and pick the word that says it.
const LessonWordRecall = "meaning_to_word"
