package webapp

import (
	"net/url"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const scopeCourseJSON = `{"book":"Primer","lessons":[
 {"lesson":1,"title":"","verb_forms":["masu"],"adjective_forms":["negative"],"words":[
  {"ja":"食べる","kana":"たべる","zh":"吃","pos":"動詞"},
  {"ja":"赤い","kana":"あかい","zh":"紅","pos":"形容詞"},
  {"ja":"山","kana":"やま","zh":"山","pos":"名詞"}]},
 {"lesson":2,"title":"","verb_forms":["te"],"words":[
  {"ja":"飲む","kana":"のむ","zh":"喝","pos":"動詞"}]}]}`

func TestDrillsKeepToTheFocusedTextbook(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	prefs := &fakeLearnerPreferencesStore{rows: map[int64]learner.Preferences{}}
	h.preferences = prefs
	course := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {scopeCourseJSON}})).Data
	if course.Lessons[0].Matched != 3 || course.Lessons[0].Entries[1].Own || course.Lessons[1].Matched != 1 {
		t.Fatalf("course = %+v, want every word matched", course.Lessons)
	}

	for range 5 {
		k := decodeEnvelope[japanese.KanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=read&set=n5", nil)).Data
		if k.Kanji.Char != "食" && k.Kanji.Char != "赤" && k.Kanji.Char != "山" {
			t.Fatalf("kanji = %q, want one written in lesson 1's words", k.Kanji.Char)
		}
		if k.Set != domain.SetN5 {
			t.Errorf("Set = %q, want the requested n5 kept", k.Set)
		}
	}

	v := decodeEnvelope[japanese.VerbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=te&set=n5", nil)).Data
	if v.Word.Kanji != "食べる" || v.Form != domain.FormMasu {
		t.Errorf("verb question = %s in %s, want 食べる in the masu form lesson 1 taught", v.Word.Kanji, v.Form)
	}
	a := decodeEnvelope[japanese.AdjectiveQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=adjective&form=past&set=n5", nil)).Data
	if a.Word.Kanji != "赤い" || a.Form != domain.AdjNegative {
		t.Errorf("adjective question = %s in %s, want 赤い in the negative form", a.Word.Kanji, a.Form)
	}

	prefs.rows[0] = learner.Preferences{Settings: []byte(`{}`), Prefs: []byte(`{"focus":"n5"}`)}
	if v := decodeEnvelope[japanese.VerbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=te&set=n5", nil)).Data; v.Form != domain.FormTe {
		t.Errorf("verb form = %s with an N5 focus, want the requested te form", v.Form)
	}
}

func TestTextbookConjugationBeforeFirstForm(t *testing.T) {
	const book = `{"book":"Starter","lessons":[
		{"lesson":1,"words":[{"ja":"食べる","kana":"たべる","zh":"吃"},{"ja":"赤い","kana":"あかい","zh":"紅"}]},
		{"lesson":2,"words":[{"ja":"山","kana":"やま","zh":"山"}], "verb_forms":["te"],"adjective_forms":["past"]}]}`
	h, _ := newTestHandlerWithStore(t)
	serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {book}})
	for _, tc := range []struct{ kind, key string }{
		{"verb", "食べる\tたべる"},
		{"adjective", "赤い\tあかい"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			target := "/ui/api/quiz?kind=" + tc.kind
			if got := decodeEnvelope[any](t, serve(t, h.handleQuiz, target, nil)).View; got != "conjugation_unavailable" {
				t.Errorf("view = %q before the first form, want conjugation_unavailable", got)
			}
			target += "&focus=" + url.QueryEscape(tc.key)
			if got := decodeEnvelope[any](t, serve(t, h.handleQuiz, target, nil)).View; got != tc.kind+"_quiz" {
				t.Errorf("focused view = %q, want %s_quiz", got, tc.kind)
			}
		})
	}
}
