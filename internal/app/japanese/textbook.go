package japanese

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func textbook(catalog *domain.Catalog) webpart.Textbook {
	return webpart.Textbook{
		Build:     catalog.BuildCourse,
		LineAudio: catalog.ExampleAudio,
		Cut:       catalog.CourseOrders,
		WordAudio: func(e course.Entry) webpart.WordAudio {
			audio, demoAudio, demoText := catalog.CourseEntryAudio(e)
			return webpart.WordAudio{Audio: audio, PitchDemoAudio: demoAudio, PitchDemoText: demoText}
		},
		Grammar: webpart.Grammar{
			Points:  catalog.CourseGrammar,
			BuiltIn: catalog.OpenGrammarDrill,
			Title:   grammarTitle(catalog),
			Audio:   catalog.GrammarAudio,
		},
	}
}

func grammarTitle(catalog *domain.Catalog) func(key string) (string, int, bool) {
	return func(key string) (string, int, bool) {
		if p, ok := catalog.Grammar.PointByKey(key); ok {
			return p.Title, p.Lesson, true
		}
		title, ok := catalog.OpenGrammar.Title(key, "")
		return title, 0, ok
	}
}

func contents(catalog *domain.Catalog) webpart.Contents {
	return webpart.Contents{Words: len(catalog.Words), Kanji: len(catalog.Kanji), Grammar: len(catalog.OpenGrammarDrill(""))}
}
