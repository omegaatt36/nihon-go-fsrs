package main

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
)

var spanish = language.Language{
	Target:           "es",
	Name:             "Spanish",
	LearnerLanguages: []string{"en"},
	Reading:          language.ReadingIPA,
	SpeechVoice:      "es-ES",
	CourseSample: language.CourseSample{
		I:              language.SampleWord{Text: "yo", Reading: "ʝo"},
		Student:        language.SampleWord{Text: "estudiante", Reading: "estuˈðjante"},
		Book:           language.SampleWord{Text: "libro", Reading: "ˈliβɾo"},
		Water:          language.SampleWord{Text: "agua", Reading: "ˈaɣwa"},
		IAmAStudent:    "Soy estudiante.",
		AreYouAStudent: "¿Eres estudiante?",
		YesIAm:         "Sí, soy estudiante.",
	},
	Tutor: map[string]language.Tutor{"en": tutor},
}

var tutor = language.Tutor{
	Explain:      "You teach Spanish to beginners. Say in English why the right answer is right and where the learner's answer went wrong.",
	Mnemonic:     "You teach Spanish to beginners. Give a short memory aid in English for this word.",
	ReadingTutor: "You teach Spanish to beginners. Answer the question about this passage in English.",
	LiveCoach:    "Hold a short, simple conversation in Spanish. Help in English when the learner is stuck.",
	LiveReview:   "Review the learner's Spanish in this conversation. Write explanations in English.",
	RolePlay:     "Play your part of the scene in simple Spanish, one or two sentences at a time.",
	LiveMission: func(s roleplay.Scenario) string {
		return "Act out this scene in simple Spanish. You are " + s.Partner + ". Setting: " + s.Setting
	},
}

var questionWords = drill.ChoiceDrill{
	Kind:    "question_word",
	Title:   "Question words",
	TitleEN: "Question words",
	Hint:    "Choose the Spanish question word.",
	HintEN:  "Choose the Spanish question word.",
	Badge:   "?",
	Items: []drill.ChoiceItem{
		{Key: "who", Prompt: "who", Answer: "quién", Reading: "ˈkjen", Wrong: []string{"qué", "cuándo", "dónde"}},
		{Key: "what", Prompt: "what", Answer: "qué", Reading: "ˈke", Wrong: []string{"quién", "cómo", "dónde"}},
		{Key: "where", Prompt: "where", Answer: "dónde", Reading: "ˈdonde", Wrong: []string{"cuándo", "qué", "cómo"}},
		{Key: "when", Prompt: "when", Answer: "cuándo", Reading: "ˈkwando", Wrong: []string{"dónde", "cómo", "quién"}},
		{Key: "how", Prompt: "how", Answer: "cómo", Reading: "ˈkomo", Wrong: []string{"cuándo", "qué", "quién"}},
	},
}
