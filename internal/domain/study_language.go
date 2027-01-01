package domain

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

var Japanese = language.Language{
	Target:           "ja",
	Name:             "Japanese",
	LearnerLanguages: []string{"en", "zh-TW"},
	Reading:          language.ReadingFurigana,
	SpeechVoice:      "ja-JP",
	Greeting:         "こんにちは。日本語を練習したいです。",
	CourseRules:      jpcourse.LessonRules,
	CourseSample: language.CourseSample{
		I: language.SampleWord{Text: "私", Reading: "わたし"}, Student: language.SampleWord{Text: "学生", Reading: "がくせい"}, Book: language.SampleWord{Text: "本", Reading: "ほん"}, Water: language.SampleWord{Text: "水", Reading: "みず"},
		IAmAStudent: "私は学生です。", AreYouAStudent: "学生ですか。", YesIAm: "はい、学生です。",
	},
	Tutor: japaneseTutor,
}
