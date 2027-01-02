package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

func newStudyWordsHandler(t *testing.T) (*Handler, *sqlite.Store) {
	t.Helper()
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindSentence)
	h.scheduler = practice.NewScheduler(store, drill.CoursePolicy())
	page := passage.OwnPage{
		Host:  languageHost{h},
		Texts: passage.OwnTexts{Host: languageHost{h}, Store: store, PerMinute: 10, TitleLength: 8},
		Study: &passage.StudyWords{Host: languageHost{h}, Own: course.OwnWords{Store: store}, Reading: func(word string) string { return "/" + word + "/" }},
	}
	h.pages = []webpart.Page{page.Page()}
	return h, store
}

func TestStudyingAWordFoundInAText(t *testing.T) {
	h, store := newStudyWordsHandler(t)
	lesson := "&course=" + importEnglishCourse(t, h) + "&lesson=1"
	post := func(path, word, meaning string) []passage.Word {
		t.Helper()
		got := decodeEnvelope[passage.Words](t, serve(t, pageHandler(t, h, "POST "+path), "/ui/api/"+path, url.Values{"word": {word}, "meaning": {meaning}}))
		if got.View != "reading_words" {
			t.Fatalf("view = %q", got.View)
		}
		return got.Data.Words
	}
	saved := func() []passage.Word {
		return decodeEnvelope[passage.View](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading", nil)).Data.Study.Words
	}
	ask := func(query string) lessonWordQuizView {
		t.Helper()
		got := decodeEnvelope[lessonWordQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind="+query, nil))
		if got.View != "lesson_word_quiz" {
			t.Fatalf("view = %q", got.View)
		}
		return got.Data
	}
	wordsStep := func() lessonStepView {
		t.Helper()
		for _, track := range getHome(t, h).Tracks {
			if track.Course != nil && len(track.Course.Today) > 0 {
				return track.Course.Today[0]
			}
		}
		t.Fatal("no plan for today")
		return lessonStepView{}
	}

	if step := wordsStep(); step.First != 0 {
		t.Errorf("step = %+v before any word is chosen", step)
	}
	if got := post("reading/study", " database ", "資料庫"); len(got) != 1 || got[0].Key != "database" || !got[0].Own || got[0].State != passage.WordNext || got[0].Reading != "/database/" {
		t.Fatalf("saved = %+v", got)
	}
	if step := wordsStep(); step.Kind != "words" || step.First != 1 {
		t.Errorf("step = %+v, want the saved word first", step)
	}
	first := ask("lesson_word" + lesson + "&plan=1")
	if first.Answer != "database" || first.Prompt != "資料庫" || first.Lesson != 0 || len(first.Options) != 4 {
		t.Fatalf("question = %+v, want the saved word with four options", first)
	}
	if got := decodeEnvelope[coursesView](t, serve(t, h.handleCourses, "/ui/api/courses", nil)).Data.Courses; len(got) != 1 || got[0].Title == course.OwnWordsTitle {
		t.Errorf("textbooks = %+v, want the saved words left out", got)
	}

	if got := post("reading/study", "teacher", ""); len(got) != 1 || got[0].Own || got[0].State != passage.WordNext || got[0].Summary != "老師" {
		t.Errorf("textbook word = %+v, want it chosen with its own meaning", got)
	}
	if got := saved(); len(got) != 1 || got[0].Key != "database" {
		t.Errorf("saved words = %+v", got)
	}
	if got := post("reading/study/remove", "teacher", ""); len(got) != 1 || got[0].State != passage.WordNew {
		t.Errorf("textbook word = %+v, want it no longer chosen", got)
	}

	serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"lesson_word"}, "key": {"database"}, "picked": {"database"}})
	if step := wordsStep(); step.First != 0 || step.Count != 1 {
		t.Errorf("step = %+v after learning the word, want it counted and no longer waiting", step)
	}
	if got := post("reading/study", "database", "數據庫"); got[0].Summary != "數據庫" || got[0].State != passage.WordMet {
		t.Errorf("changed = %+v, want the new meaning and the progress kept", got)
	}
	seedDueProgress(t, store, drill.KindLessonWord, drill.LessonWordRecall, "database")
	if due := ask("due"); due.Answer != "database" || due.Prompt != "數據庫" {
		t.Errorf("due = %+v, want the saved word back for review", due)
	}

	if got := post("reading/study/remove", "database", ""); len(got) != 0 || len(saved()) != 0 {
		t.Errorf("after removing = %+v, %+v", got, saved())
	}
	if got := decodeEnvelope[map[string]any](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil)); got.View == "lesson_word_quiz" {
		t.Errorf("a removed word is still asked: %+v", got.Data)
	}
}

func TestWordsThatCannotBeStudied(t *testing.T) {
	h, _ := newStudyWordsHandler(t)
	study := pageHandler(t, h, "POST reading/study")
	for _, c := range []struct {
		word, meaning string
		want          int
	}{
		{"", "資料庫", http.StatusBadRequest},
		{strings.Repeat("a", 61), "資料庫", http.StatusBadRequest},
		{"database", " ", http.StatusUnprocessableEntity},
		{"database", strings.Repeat("字", 61), http.StatusUnprocessableEntity},
	} {
		if rec := serveStatus(study, "/ui/api/reading/study", url.Values{"word": {c.word}, "meaning": {c.meaning}}); rec.Code != c.want {
			t.Errorf("%.8q %.8q: status %d, want %d", c.word, c.meaning, rec.Code, c.want)
		}
	}
	for _, request := range h.pages[0].Requests {
		if !strings.HasPrefix(request.Path, "reading/study") {
			continue
		}
		guest := func(w http.ResponseWriter, r *http.Request) { request.Serve(w, r, -1) }
		if rec := serveStatus(guest, "/ui/api/"+request.Path, url.Values{"word": {"database"}, "meaning": {"資料庫"}}); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a guest: status %d, want 403", request.Path, rec.Code)
		}
	}
}
