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
		Notes: func(c course.Course, lesson int) []webpart.GrammarNote {
			var notes []webpart.GrammarNote
			for _, g := range catalog.CourseGrammar(c, lesson, true) {
				n := webpart.GrammarNote{Key: g.ItemKey(), Title: g.Point.Title, Pattern: g.Point.Pattern, Note: g.Point.Note}
				for _, e := range g.Examples {
					n.Examples = append(n.Examples, webpart.NoteExample{Target: e.Target, Meaning: e.Meaning, Audio: catalog.GrammarAudio(g.Point.Key, e.Target)})
				}
				notes = append(notes, n)
			}
			return notes
		},
	}
}

func contents(catalog *domain.Catalog) webpart.Contents {
	return webpart.Contents{Words: len(catalog.Words), Kanji: len(catalog.Kanji), Grammar: len(catalog.OpenGrammarDrill(""))}
}
