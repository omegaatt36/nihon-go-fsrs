package webapp

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func wantDueFigures(t *testing.T, h *Handler, mcpServer http.Handler, secret, when string, want int) {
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
	reminder, err := (&Server{handler: h}).DueCounts(t.Context(), 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{
		"home": home.TotalDue.Count, "statistics": sections, "AI assistants": today.TotalDue, "reminder": drill.Due(reminder), "forecast": stats.Forecast[0].DueCount,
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

func TestDueFiguresMatchTheReviewQueue(t *testing.T) {
	h, mcpServer, secret := newMCPTestHandler(t, nil)
	store := h.ownWords.Store.(*sqlite.Store)
	now := time.Now()
	overdue := now.Add(-time.Hour)
	kana, verb := findKana(t, domain.KindYoon), findVerb(t, domain.LevelN4)
	word, known := testutil.Words()[0], testutil.Words()[1]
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

	wantDueFigures(t, h, mcpServer, secret, "with the textbook", 4)
	if _, err := store.DeleteCourse(t.Context(), 0, id); err != nil {
		t.Fatal(err)
	}
	wantDueFigures(t, h, mcpServer, secret, "without the textbook", 3)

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
