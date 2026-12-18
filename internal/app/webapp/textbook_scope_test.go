package webapp

import (
	"net/url"
	"testing"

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
	prefs := &fakeLearnerPreferencesStore{rows: map[int64]domain.LearnerPreferences{}}
	h.preferences = prefs
	course := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {scopeCourseJSON}})).Data
	if course.Lessons[0].Matched != 3 || course.Lessons[0].Entries[1].Own || course.Lessons[1].Matched != 1 {
		t.Fatalf("course = %+v, want every word matched", course.Lessons)
	}

	for range 5 {
		k := decodeEnvelope[kanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=read&set=n5", nil)).Data
		if k.Kanji.Char != "食" && k.Kanji.Char != "赤" && k.Kanji.Char != "山" {
			t.Fatalf("kanji = %q, want one written in lesson 1's words", k.Kanji.Char)
		}
		if k.Set != domain.SetN5 {
			t.Errorf("Set = %q, want the requested n5 kept", k.Set)
		}
	}

	v := decodeEnvelope[verbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=te&set=n5", nil)).Data
	if v.Word.Kanji != "食べる" || v.Form != domain.FormMasu {
		t.Errorf("verb question = %s in %s, want 食べる in the masu form lesson 1 taught", v.Word.Kanji, v.Form)
	}
	a := decodeEnvelope[adjectiveQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=adjective&form=past&set=n5", nil)).Data
	if a.Word.Kanji != "赤い" || a.Form != domain.AdjNegative {
		t.Errorf("adjective question = %s in %s, want 赤い in the negative form", a.Word.Kanji, a.Form)
	}

	prefs.rows[0] = domain.LearnerPreferences{Settings: []byte(`{}`), Prefs: []byte(`{"focus":"n5"}`)}
	if v := decodeEnvelope[verbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=te&set=n5", nil)).Data; v.Form != domain.FormTe {
		t.Errorf("verb form = %s with an N5 focus, want the requested te form", v.Form)
	}
}

func TestKeepFormFallsBackToTheLatestTaught(t *testing.T) {
	taught := []domain.VerbForm{domain.FormMasu, domain.FormTe}
	if got := keepForm(domain.FormTe, taught); got != domain.FormTe {
		t.Errorf("keepForm(te) = %s, want te", got)
	}
	if got := keepForm(domain.FormPassive, taught); got != domain.FormTe {
		t.Errorf("keepForm(passive) = %s, want te, the latest taught", got)
	}
	if got := keepForm(domain.FormPassive, nil); got != domain.FormPassive {
		t.Errorf("keepForm(passive) = %s with no forms named, want passive", got)
	}
}

func TestScopedPickMapsBackToThePool(t *testing.T) {
	pool := []string{"a", "b", "c", "d"}
	first := func(p []string) int { return 0 }
	if got := scopedPick(func(s string) bool { return s == "c" || s == "d" }, first)(pool); got != 2 {
		t.Errorf("scoped pick = %d, want 2, the first kept item's index in the pool", got)
	}
	if got := scopedPick(func(string) bool { return false }, first)(pool); got != 0 {
		t.Errorf("scoped pick = %d, want the whole pool when nothing is kept", got)
	}
	if got := scopedPick(func(string) bool { return true }, func([]string) int { return -1 })(pool); got != -1 {
		t.Errorf("scoped pick = %d, want -1 when the picker finds nothing", got)
	}
}
