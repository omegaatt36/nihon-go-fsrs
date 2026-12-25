package webapp

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
)

// Every place that names a number of reviews must name the one the queue hands
// out, or Home sends the learner to an empty queue and the reminder calls them
// back every day for nothing.
func TestDueFiguresMatchTheReviewQueue(t *testing.T) {
	h, mcpServer, secret := newMCPTestHandler(t, nil)
	store := h.courses.(*sqlite.Store)
	now := time.Now()
	overdue := now.Add(-time.Hour)
	kana, verb := findKana(t, domain.KindYoon), findVerb(t, domain.LevelN4)
	word, known := h.catalog.Words[0], h.catalog.Words[1]
	seedProgressDue(t, store, domain.ItemKana, string(domain.DirectionReverse), kana.ItemKey(), overdue)
	seedProgressDue(t, store, domain.ItemVerb, string(domain.FormTa), verb.ItemKey(), overdue)
	seedProgressDue(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), word.ItemKey(), overdue)

	seedProgressDue(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), known.ItemKey(), overdue)
	if err := store.Mark(t.Context(), 0, known.ItemKey(), domain.MarkKnown); err != nil {
		t.Fatal(err)
	}
	const textbookWord = "月見草\tつきみそう"
	seedProgressDue(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), textbookWord, overdue)
	book := course.Course{Title: "練習帳", CurrentLesson: 1, Lessons: []course.Lesson{{
		Number: 1, Entries: []course.Entry{{Word: "月見草", Reading: "つきみそう", Meaning: "evening primrose"}},
	}}}
	id, err := store.SaveCourse(t.Context(), 0, book, true)
	if err != nil {
		t.Fatal(err)
	}

	agree := func(when string, want int) {
		t.Helper()
		home := getHome(t, h)
		stats, sections := getStats(t, h), 0
		for _, section := range stats.Sections {
			sections += section.DueNow
		}
		_, res := callTool(t, mcpServer, secret, "get_today", `{}`)
		var today todayJSON
		if err := json.Unmarshal(res.StructuredContent, &today); err != nil {
			t.Fatal(err)
		}
		reminder, err := (&Server{handler: h}).DueCounts(t.Context(), 0, now)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{
			"home": home.TotalDue.Count, "statistics": sections, "AI assistants": today.TotalDue, "reminder": domain.DrillDue(reminder), "forecast": stats.Forecast[0].DueCount,
		}
		for place, n := range got {
			if n != want {
				t.Errorf("%s: %s says %d due, want %d", when, place, n, want)
			}
		}
		if home.DueAvailable != (want > 0) {
			t.Errorf("%s: home offers the queue = %v with %d due", when, home.DueAvailable, want)
		}
	}
	agree("with the textbook", 4)
	if _, err := store.DeleteCourse(t.Context(), 0, id); err != nil {
		t.Fatal(err)
	}
	agree("without the textbook", 3)

	asked := 0
	for ; asked <= 5; asked++ {
		got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
		if got.View == "due_unavailable" {
			break
		}
		answerDueCorrect(t, h, got.View, got.Data)
	}
	if asked != 3 {
		t.Errorf("the queue asked %d items, want the 3 every figure named", asked)
	}
}
