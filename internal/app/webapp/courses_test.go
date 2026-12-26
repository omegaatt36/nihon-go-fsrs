package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const testCourseJSON = `{"book":"課本","lessons":[
 {"lesson":1,"title":"第一課","words":[
  {"ja":"私","kana":"わたし","zh":"我","pos":"代名詞"},
  {"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"},
  {"ja":"先生","kana":"せんせい","zh":"老師","pos":"名詞"},
  {"ja":"テレビ","kana":"テレビ","zh":"電視","pos":"名詞"},
  {"ja":"田中","kana":"たなか","zh":"人名","pos":"名詞"}],
  "examples":[{"ja":"私は学生です。","zh":"我是學生。"}]},
 {"lesson":2,"title":"","words":[
  {"ja":"本","kana":"ほん","zh":"書","pos":"名詞"},
  {"ja":"雑誌","kana":"ざっし","zh":"雜誌","pos":"名詞"},
  {"ja":"辞書","kana":"じしょ","zh":"字典","pos":"名詞"},
  {"ja":"新聞","kana":"しんぶん","zh":"報紙","pos":"名詞"}],
  "examples":[]}]}`

func TestCourseImportOneLessonFile(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	first := importTestCourse(t, h)
	lesson := `{"book":"課本","lesson":3,"title":"第三課","words":[{"ja":"学校","kana":"がっこう","zh":"學校","pos":"名詞"}],"examples":[{"ja":"学校へ行きます。","zh":"去學校。"}]}`
	got := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {lesson}})).Data
	if got.ID != first.ID || len(got.Lessons) != 3 || got.Lessons[2].Title != "第三課" || got.Lessons[0].Words != 5 {
		t.Fatalf("course = %+v, want lesson 3 added beside the first two", got)
	}
	if got.Imported == nil || !got.Imported.Partial || !slices.Equal(got.Imported.Lessons, []int{3}) || got.Imported.Matched != 1 {
		t.Errorf("Imported = %+v, want lesson 3 alone, matched", got.Imported)
	}
}

func importTestCourse(t *testing.T, h *Handler) courseView {
	t.Helper()
	got := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testCourseJSON}}))
	if got.View != "course" {
		t.Fatalf("view = %q, want course", got.View)
	}
	return got.Data
}

func TestCourseImportReportsMatches(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	c := importTestCourse(t, h)
	if c.Title != "課本" || c.CurrentLesson != 1 || len(c.Lessons) != 2 {
		t.Fatalf("course = %+v, want two lessons starting at lesson 1", c)
	}
	if c.Imported == nil || c.Imported.Entries != 9 || c.Imported.Matched != 8 || c.Imported.Own != 1 || c.Imported.Skipped != 0 || !slices.Equal(c.Imported.Unmatched, []string{"田中（たなか）"}) {
		t.Errorf("Imported = %+v, want 8 of 9 matched and 田中 drilled as its own word", c.Imported)
	}
	if l := c.Lessons[0]; l.Words != 5 || l.Matched != 5 || l.Entries[4].Key != "田中\tたなか" || !l.Entries[4].Own || l.Entries[0].Own || l.Entries[0].Key != "私\tわたし" {
		t.Errorf("lesson 1 = %+v, want every word drillable and 田中 its own word", l)
	}
	if l := c.Lessons[0]; l.Entries[0].POS != "代名詞" || len(l.Examples) != 1 || l.Examples[0].ZH != "我是學生。" {
		t.Errorf("lesson 1 = %+v, want pos and the example sentence", l)
	}
	if c.Imported.Partial || !slices.Equal(c.Imported.Lessons, []int{1, 2}) {
		t.Errorf("Imported = %+v, want a whole book with lessons 1 and 2", c.Imported)
	}

	list := decodeEnvelope[coursesView](t, serve(t, h.handleCourses, "/ui/api/courses", nil)).Data
	if len(list.Courses) != 1 || list.Courses[0].Matched != 9 || list.Courses[0].Lessons != 2 {
		t.Errorf("courses = %+v, want the imported course with all 9 words drillable", list.Courses)
	}
}

func TestCourseImportRejectsBadFiles(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	rec := serveStatus(h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {`{"book":"x"}`}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	got := decodeEnvelope[coursesView](t, rec)
	if got.View != "courses" || got.Data.Error == "" || got.Data.Data != `{"book":"x"}` {
		t.Errorf("courses = %+v, want the error and the pasted text back", got.Data)
	}
}

func TestCourseImportRefusesGuests(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	putSession(t, h.sessions, "test-session", -42)
	rec := serveStatus(h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testCourseJSON}})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if got := decodeEnvelope[coursesView](t, rec).Data; !got.Guest || len(got.Courses) != 0 {
		t.Errorf("courses = %+v, want a guest with nothing stored", got)
	}
}

func TestCourseQuizServesOnlyCourseWords(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	c := importTestCourse(t, h)
	id := strconv.FormatInt(c.ID, 10)
	lesson1 := []string{"私\tわたし", "学生\tがくせい", "先生\tせんせい", "テレビ\tテレビ", "田中\tたなか"}
	if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 10, Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}

	for range 8 {
		q := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=vocab&direction=reading_to_meaning&course="+id+"&lesson=1", nil)).Data
		if !slices.Contains(lesson1, q.Word.ItemKey()) {
			t.Fatalf("lesson 1 quiz asked %q", q.Word.ItemKey())
		}
		if !strings.Contains(q.NextHref, "&course="+id+"&lesson=1") || q.Set != "all" {
			t.Errorf("NextHref = %q set = %q, want the course scope kept", q.NextHref, q.Set)
		}
		answer := url.Values{"kind": {"vocab"}, "direction": {"reading_to_meaning"}, "set": {"all"}, "key": {q.Word.ItemKey()}, "picked": {q.Answer}, "input": {"choice"}}
		serve(t, h.handleAnswer, "/ui/api/answer", answer)
	}

	q := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=vocab&direction=reading_to_meaning&course="+id+"&lesson=2&scope=only", nil)).Data
	if slices.Contains(lesson1, q.Word.ItemKey()) || !strings.HasSuffix(q.NextHref, "&scope=only") {
		t.Errorf("lesson 2 only asked %q with NextHref %q", q.Word.ItemKey(), q.NextHref)
	}
}

func TestCourseQuizUnknownCourse(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	if rec := serveStatus(h.handleQuiz, "/ui/api/quiz?kind=vocab&course=999&lesson=1", nil); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestCourseCurrentLessonAndDelete(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := strconv.FormatInt(importTestCourse(t, h).ID, 10)

	got := decodeEnvelope[courseView](t, serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {id}, "lesson": {"2"}})).Data
	if got.CurrentLesson != 2 || got.Imported != nil {
		t.Errorf("course = %+v, want lesson 2 and no import report", got)
	}
	if rec := serveStatus(h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {id}, "lesson": {"0"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("lesson 0 status = %d, want 400", rec.Code)
	}

	list := decodeEnvelope[coursesView](t, serve(t, h.handleCourseDelete, "/ui/api/course/delete", url.Values{"id": {id}})).Data
	if len(list.Courses) != 0 {
		t.Errorf("courses after delete = %+v, want none", list.Courses)
	}
	if rec := serveStatus(h.handleCourse, "/ui/api/course?id="+id, nil); rec.Code != http.StatusNotFound {
		t.Errorf("deleted course status = %d, want 404", rec.Code)
	}
}

func TestCourseOpensTheLessonTheLinkNames(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	book := importTestCourse(t, h)
	path := "/ui/api/course?id=" + strconv.FormatInt(book.ID, 10)
	for _, tt := range []struct {
		name  string
		query string
		want  int
	}{
		{"a lesson of the book", "&lesson=2", 2},
		{"no lesson", "", 0},
		{"a lesson the book does not have", "&lesson=99", 0},
		{"no number", "&lesson=two", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeEnvelope[courseView](t, serve(t, h.handleCourse, path+tt.query, nil)).Data
			if got.OpenLesson != tt.want || got.CurrentLesson != 1 {
				t.Errorf("open = %d, current = %d; want %d open and lesson 1 still current", got.OpenLesson, got.CurrentLesson, tt.want)
			}
		})
	}
}

func TestCoursesNeedAStore(t *testing.T) {
	h := newTestHandler(t)
	if rec := serveStatus(h.handleCourses, "/ui/api/courses", nil); rec.Code != http.StatusNotImplemented {
		t.Errorf("status = %d, want 501 without a store", rec.Code)
	}
	if getHome(t, h).CoursesAvailable {
		t.Error("home offers courses without a store")
	}
	h2, _ := newTestHandlerWithStore(t)
	if !getHome(t, h2).CoursesAvailable {
		t.Error("home hides courses with a store")
	}
}

func TestSummaryAgainKeepsCourseScope(t *testing.T) {
	form := url.Values{"kind": {"vocab"}, "direction": {"kanji_to_reading"}, "set": {"all"}, "course": {"3"}, "lesson": {"2"}, "scope": {"only"}}
	req, _ := http.NewRequest(http.MethodPost, "/ui/api/summary", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if got, want := newTestHandler(t).summaryAgainHref(req), "/ui/quiz?kind=vocab&direction=kanji_to_reading&set=all&course=3&lesson=2&scope=only"; got != want {
		t.Errorf("summaryAgainHref = %q, want %q", got, want)
	}
}

// A textbook word the word list lacks drills under its own key, so once
// practised it comes back through the due queue and opens in browse.
func TestCourseOwnWordReviews(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	importTestCourse(t, h)
	key := "田中\tたなか"

	seedDueProgress(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), key)
	if q := getDueVocab(t, h); q.Word.ItemKey() != key || q.Answer != "人名" {
		t.Errorf("due quiz asked %q with answer %q, want the own word %q", q.Word.ItemKey(), q.Answer, key)
	}

	got := decodeEnvelope[japanese.BrowseItemView](t, serve(t, pageHandler(t, h, "GET browse/item"), "/ui/api/browse/item?key="+url.QueryEscape(key), nil))
	if got.View != "browse_item" {
		t.Errorf("browse view = %q, want browse_item for the own word", got.View)
	}
}

func TestCourseShowsWhatEachLessonCanDo(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	book := importTestCourse(t, h)
	seedLearnedProgress(t, store, domain.ItemSentence, domain.SentenceCompose, "私は学生です。")
	seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), book.Lessons[0].Entries[0].Key)

	got := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+strconv.FormatInt(book.ID, 10), nil)).Data
	lesson1 := got.Lessons[0]
	if want := (course.LessonCanDo{Sentences: 1, Understood: 1, Words: 5, Known: 1}); lesson1.CanDo != want {
		t.Errorf("lesson 1 CanDo = %+v, want %+v", lesson1.CanDo, want)
	}
	if len(lesson1.Examples) != 1 || !lesson1.Examples[0].Understood {
		t.Errorf("lesson 1 examples = %+v, want the learned sentence understood", lesson1.Examples)
	}
	if want := (course.LessonCanDo{Words: 4}); got.Lessons[1].CanDo != want {
		t.Errorf("lesson 2 CanDo = %+v, want %+v", got.Lessons[1].CanDo, want)
	}

	home := getHome(t, h)
	if c := home.Tracks[0].Course; c == nil || c.CanDo != lesson1.CanDo {
		t.Errorf("home course track = %+v, want lesson 1's can-do", c)
	}
}

func attachTestAudioManifest(h *Handler, items map[string]domain.AudioManifestItem) {
	m := &domain.AudioManifest{Items: items}
	m.Index()
	h.catalog = h.catalog.WithAudioManifest(m)
}

func TestCourseViewAudioResolution(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	coursePayload := `{"book":"音檔課本","lessons":[{"lesson":1,"title":"第一課","words":[
		{"ja":"私","kana":"わたし","zh":"我","pos":"代名詞"},
		{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"},
		{"ja":"書きます","kana":"かきます","zh":"寫","pos":"動詞"},
		{"ja":"聞きます","kana":"ききます","zh":"聽","pos":"動詞"},
		{"ja":"独自語","kana":"どくじご","zh":"自訂詞","pos":"名詞"}
	],"examples":[
		{"ja":"私は学生です。","zh":"我是學生。"},
		{"ja":"これは本です。","zh":"這是書。"}
	]}]}`

	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioWordDemoID("学生", "がくせい", nil): {
			Kind: "word", Text: "学生が", Reading: "がくせいが",
			File: "words/gakusei-demo.mp3", Rev: "d111",
			TextSHA256: domain.SHA256Hex("学生が"),
		},
		domain.AudioWordID("聞きます", "ききます", nil): {
			Kind: "word", Text: "聞きます", Reading: "ききます",
			File: "words/kikimasu.mp3", Rev: "k111",
			TextSHA256: domain.SHA256Hex("聞きます"),
		},
		domain.AudioWordID("独自語", "どくじご", nil): {
			Kind: "word", Text: "独自語", Reading: "どくじご",
			File: "words/dokuji.mp3", Rev: "u111",
			TextSHA256: domain.SHA256Hex("独自語"),
		},
		domain.AudioExampleID("私は学生です。"): {
			Kind: "example", Text: "私は学生です。", Reading: "わたしはがくせいです。",
			File: "examples/watashi.mp3", Rev: "e111",
			TextSHA256: domain.SHA256Hex("私は学生です。"),
		},
	})

	imported := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {coursePayload}})).Data
	id := strconv.FormatInt(imported.ID, 10)
	got := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data
	if len(got.Lessons) != 1 || len(got.Lessons[0].Entries) != 5 {
		t.Fatalf("unexpected course entries: %+v", got.Lessons)
	}
	entries := got.Lessons[0].Entries

	entryTests := []struct {
		name      string
		idx       int
		wantKey   string
		wantOwn   bool
		wantAudio string
		wantDemo  string
		wantText  string
	}{
		{
			name:      "matched word inherits shared catalog audio",
			idx:       0,
			wantKey:   "私\tわたし",
			wantAudio: "00000000000000000000000000000006.mp3",
		},
		{
			name:      "matched word gets manifest pitch demo alongside catalog audio",
			idx:       1,
			wantKey:   "学生\tがくせい",
			wantAudio: "00000000000000000000000000000004.mp3",
			wantDemo:  "words/gakusei-demo.mp3?v=d111",
			wantText:  "学生が",
		},
		{
			name:      "masu form never falls back to dictionary audio",
			idx:       2,
			wantKey:   "書く\tかく",
			wantAudio: "",
		},
		{
			name:      "masu form uses its own manifest clip",
			idx:       3,
			wantKey:   "聞く\tきく",
			wantAudio: "words/kikimasu.mp3?v=k111",
		},
		{
			name:      "unmatched course-unique own word gets manifest audio",
			idx:       4,
			wantKey:   "独自語\tどくじご",
			wantOwn:   true,
			wantAudio: "words/dokuji.mp3?v=u111",
		},
	}

	for _, tc := range entryTests {
		t.Run(tc.name, func(t *testing.T) {
			e := entries[tc.idx]
			if e.Key != tc.wantKey || e.Own != tc.wantOwn || e.Audio != tc.wantAudio || e.PitchDemoAudio != tc.wantDemo || e.PitchDemoText != tc.wantText {
				t.Errorf("entry = %+v, want key=%q own=%v audio=%q demo=(%q, %q)", e, tc.wantKey, tc.wantOwn, tc.wantAudio, tc.wantDemo, tc.wantText)
			}
		})
	}

	ownKey := "独自語\tどくじご"
	browseGot := decodeEnvelope[japanese.BrowseItemView](t, serve(t, pageHandler(t, h, "GET browse/item"), "/ui/api/browse/item?key="+url.QueryEscape(ownKey), nil)).Data
	if browseGot.Word.Audio != "words/dokuji.mp3?v=u111" || !browseGot.HasAudio {
		t.Errorf("browse own word audio = %q (hasAudio=%v), want manifest clip", browseGot.Word.Audio, browseGot.HasAudio)
	}
	seedDueProgress(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), ownKey)
	if dueGot := getDueVocab(t, h); dueGot.Word.ItemKey() != ownKey || dueGot.Word.Audio != "words/dokuji.mp3?v=u111" {
		t.Errorf("due own word = %+v, want manifest audio", dueGot.Word)
	}

	exampleTests := []struct {
		name      string
		idx       int
		wantAudio string
	}{
		{name: "lesson example with manifest clip", idx: 0, wantAudio: "examples/watashi.mp3?v=e111"},
		{name: "lesson example without clip", idx: 1, wantAudio: ""},
	}
	for _, tc := range exampleTests {
		t.Run(tc.name, func(t *testing.T) {
			ex := got.Lessons[0].Examples[tc.idx]
			if ex.Audio != tc.wantAudio {
				t.Errorf("example[%d].Audio = %q, want %q", tc.idx, ex.Audio, tc.wantAudio)
			}
		})
	}
}

func TestCourseImportLocalizedError(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	for _, tc := range []struct {
		name, locale, data, want string
	}{
		{"json", "en", "{bad", "line 1"},
		{"leading whitespace", "zh-TW", "\n  {\n bad", "第 3 行"},
		{"table", "en", "book,lesson,ja\nBook,1,\"bad", "line 2"},
		{"invalid book", "zh-TW", `{"lesson":1}`, "book"},
		{"file size", "en", strings.Repeat("x", course.MaxBytes+1), "2 MiB"},
		{"missing word", "zh-TW", `{"book":"A","lesson":3,"words":[{}]}`, "第 3 課第 1 個單字"},
		{"missing example", "en", `{"book":"A","lesson":2,"examples":[{}]}`, "example 1"},
		{"duplicate lesson", "en", `{"book":"A","lessons":[{"lesson":3},{"lesson":3}]}`, "unique"},
		{"wrong field type", "zh-TW", `{"book":"A","lesson":"first"}`, "lesson 欄位"},
		{"wrong row type", "en", "book,lesson,ja,type\nA,1,水,bogus", "row 2"},
		{"wrong row number", "zh-TW", "book,lesson,ja\nA,錯,水", "第 2 列"},
		{"incomplete json", "en", `{"book":`, "incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"data": {tc.data}}
			req := authenticatedTestRequest(http.MethodPost, "/ui/api/courses/import", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("X-Nihongo-Locale", tc.locale)
			rec := httptest.NewRecorder()
			h.handleCourseImport(rec, req)
			got := decodeEnvelope[coursesView](t, rec).Data
			if rec.Code != http.StatusUnprocessableEntity || got.Data != tc.data || !strings.Contains(got.Error, tc.want) || strings.Contains(got.Error, "invalid character") {
				t.Errorf("status %d, error %q, want original data and a localized error containing %q", rec.Code, got.Error, tc.want)
			}
		})
	}
}

func TestCourseShowsTheLessonDialogue(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	lesson := `{"book":"練習帳","lesson":1,"title":"","words":[{"ja":"学生","kana":"がくせい","zh":"學生"}],
		"dialogue":[{"speaker":"A","ja":"学生ですか。","zh":"是學生嗎？"},{"speaker":"B","ja":"はい、学生です。"}]}`
	got := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {lesson}})).Data
	want := []courseLineView{{Speaker: "A", JA: "学生ですか。", ZH: "是學生嗎？"}, {Speaker: "B", JA: "はい、学生です。"}}
	if len(got.Lessons) != 1 || !slices.Equal(got.Lessons[0].Dialogue, want) {
		t.Errorf("lessons = %+v, want the dialogue %+v", got.Lessons, want)
	}
	if got.RolePlay {
		t.Error("RolePlay is true without Gemini")
	}
}
