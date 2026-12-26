package webapp

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const testCheckCourseJSON = `{"book":"小測課本","lessons":[
 {"lesson":1,"title":"第一課","words":[
  {"ja":"私","kana":"わたし","zh":"我","pos":"代名詞"},
  {"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"},
  {"ja":"先生","kana":"せんせい","zh":"老師","pos":"名詞"},
  {"ja":"テレビ","kana":"テレビ","zh":"電視","pos":"名詞"},
  {"ja":"田中","kana":"たなか","zh":"人名","pos":"名詞"}],
  "examples":[
  {"ja":"私は学生です。","zh":"我是學生。"},
  {"ja":"私は学生ではありません。","zh":"我不是學生。"},
  {"ja":"田中さんは先生です。","zh":"田中先生是老師。"},
  {"ja":"田中さんは先生ですか。","zh":"田中先生是老師嗎？"}]},
 {"lesson":2,"title":"第二課","words":[
  {"ja":"本","kana":"ほん","zh":"書","pos":"名詞"}]}]}`

// checkQuestion is the union of the question views a lesson check asks.
type checkQuestion struct {
	ItemKey  string
	Word     domain.Word
	NextHref string
	First    bool
}

var kindOfCheckView = map[string]study.ItemKind{
	"vocab_quiz": domain.ItemVocab, "type_vocab": domain.ItemVocab,
	"sentence_quiz": domain.ItemSentence, "grammar_quiz": domain.ItemGrammar, "order_quiz": domain.ItemOrder,
}

func TestLessonCheckAsksEachItemOnceAndPasses(t *testing.T) {
	ctx := context.Background()
	h, _ := newTestHandlerWithStore(t)
	course := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testCheckCourseJSON}})).Data.ID
	id := strconv.FormatInt(course, 10)

	// An answer before the check starts does not count toward it.
	if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemSentence, domain.SentenceCompose, "私は学生です。", true, study.InputChoice, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	href := "/ui/api/quiz?kind=checkpoint&course=" + id + "&lesson=1"
	asked := map[domain.LessonCheckItem]bool{}
	total := ""
	for i := 0; ; i++ {
		rec := serve(t, h.handleQuiz, href, nil)
		got := decodeEnvelope[checkQuestion](t, rec)
		if got.View == "due_unavailable" {
			break
		}
		if i == 0 {
			total = rec.Header().Get(roundTotalHeader)
		}
		kind, ok := kindOfCheckView[got.View]
		if !ok || i > domain.LessonCheckSize {
			t.Fatalf("question %d is view %q, want a lesson question and at most %d of them", i, got.View, domain.LessonCheckSize)
		}
		key := got.Data.ItemKey
		if kind == domain.ItemVocab {
			key = got.Data.Word.ItemKey()
		}
		item := domain.LessonCheckItem{Kind: kind, ItemKey: key}
		if asked[item] {
			t.Fatalf("%v asked twice", item)
		}
		asked[item] = true
		if !strings.Contains(got.Data.NextHref, "since=") {
			t.Fatalf("NextHref = %q, want the check's start kept", got.Data.NextHref)
		}
		href = got.Data.NextHref
		// The first question is missed; an in-round retry of it does not count.
		if err := h.scheduler.RecordAnswer(ctx, 0, kind, "", key, i != 0, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := h.scheduler.RecordAnswer(ctx, 0, kind, "", key, true, study.InputChoice, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(asked) < 7 {
		t.Fatalf("asked %d items, want the lesson's five words and at least two sentences", len(asked))
	}
	if total != strconv.Itoa(len(asked)) {
		t.Errorf("round total header = %q, want the %d questions the check asked", total, len(asked))
	}

	next, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	form := next.Query()
	form.Set("correct", "0")
	form.Set("total", "0")
	sum := decodeEnvelope[summaryView](t, serve(t, h.handleSummary, "/ui/summary", form)).Data
	c := sum.Check
	if c == nil || !c.Finished || !c.Passed || c.Correct != len(asked)-1 || c.Total != len(asked) {
		t.Fatalf("check result = %+v, want all but the first right of %d and a pass", c, len(asked))
	}
	if sum.Correct != c.Correct || sum.Total != c.Total {
		t.Errorf("summary score = %d/%d, want the check's own %d/%d", sum.Correct, sum.Total, c.Correct, c.Total)
	}
	if c.Next == nil || c.Next.Lesson != 2 {
		t.Errorf("next = %+v, want lesson 2 offered", c.Next)
	}
	if strings.Contains(sum.AgainHref, "since=") || !strings.Contains(sum.AgainHref, "kind=checkpoint") {
		t.Errorf("AgainHref = %q, want a new check of the lesson", sum.AgainHref)
	}

	page := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data
	if ch := page.Lessons[0].Check; ch == nil || !ch.Passed || !ch.Ready {
		t.Errorf("lesson 1 check = %+v, want ready and passed", ch)
	}
	if ch := page.Lessons[1].Check; ch == nil || ch.Ready || ch.Passed {
		t.Errorf("lesson 2 check = %+v, want too little to ask", ch)
	}
}

// The drills teach a sentence or a grammar point nobody answered before asking
// it. A check would give its answer away, so it asks straight off.
func TestLessonCheckNeverShowsAnItemFirst(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	href := "/ui/api/quiz?kind=checkpoint&course=" + importSampleCourse(t, h) + "&lesson=1"
	asked := map[study.ItemKind]bool{}
	for range domain.LessonCheckSize + 1 {
		got := decodeEnvelope[checkQuestion](t, serve(t, h.handleQuiz, href, nil))
		if got.View == "due_unavailable" {
			break
		}
		kind, key := kindOfCheckView[got.View], got.Data.ItemKey
		if kind == domain.ItemVocab {
			key = got.Data.Word.ItemKey()
		}
		asked[kind] = true
		if got.Data.First {
			t.Errorf("the check shows %s %q before asking it", got.View, key)
		}
		if err := h.scheduler.RecordAnswer(t.Context(), 0, kind, "", key, true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
		href = got.Data.NextHref
	}
	for _, kind := range []study.ItemKind{domain.ItemVocab, domain.ItemSentence, domain.ItemGrammar, domain.ItemOrder} {
		if !asked[kind] {
			t.Errorf("the check asked no %s question, want one of each drill", kind)
		}
	}
}

func TestLessonCheckSummaryOfAnUnfinishedCheckSavesNothing(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	course := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testCheckCourseJSON}})).Data.ID
	form := url.Values{
		"kind": {"checkpoint"}, "course": {strconv.FormatInt(course, 10)}, "lesson": {"1"},
		"since": {strconv.FormatInt(time.Now().Unix(), 10)}, "correct": {"0"}, "total": {"0"},
	}
	c := decodeEnvelope[summaryView](t, serve(t, h.handleSummary, "/ui/summary", form)).Data.Check
	if c == nil || c.Finished || c.Passed || c.Next != nil {
		t.Fatalf("check result = %+v, want an unfinished check", c)
	}
	if checks, _ := store.LessonChecks(context.Background(), 0, course); len(checks) != 0 {
		t.Errorf("stored checks = %+v, want none for an unfinished check", checks)
	}
}

func TestParseLessonCheck(t *testing.T) {
	now := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		query     string
		ok        bool
		wantSince time.Time
	}{
		{"recent start kept", "course=3&lesson=2&since=" + strconv.FormatInt(now.Add(-time.Hour).Unix(), 10), true, now.Add(-time.Hour)},
		{"missing start is now", "course=3&lesson=2", true, now},
		{"stale start is now", "course=3&lesson=2&since=" + strconv.FormatInt(now.Add(-48*time.Hour).Unix(), 10), true, now},
		{"future start is now", "course=3&lesson=2&since=" + strconv.FormatInt(now.Add(time.Hour).Unix(), 10), true, now},
		{"no course", "lesson=2", false, time.Time{}},
		{"no lesson", "course=3", false, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, _ := url.ParseQuery(tt.query)
			got, ok := parseLessonCheck(v, now)
			if ok != tt.ok || (ok && !got.since.Equal(tt.wantSince)) {
				t.Errorf("parseLessonCheck(%q) = %+v, %v; want since %v, %v", tt.query, got, ok, tt.wantSince, tt.ok)
			}
		})
	}
}
