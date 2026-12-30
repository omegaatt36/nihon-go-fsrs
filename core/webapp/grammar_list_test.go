package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestGrammarListShowsEveryStarterPoint(t *testing.T) {
	h := newOpenGrammarHandler(t)
	page := pageNamed(t, h, "grammar")
	list := decodeEnvelope[japanese.GrammarListView](t, serve(t, h.signedIn(page.Get), "/ui/api/grammar", nil))
	if list.View != "grammar_list" || len(list.Data.Points) != len(domain.StarterGrammar) || list.Data.Started != 0 {
		t.Fatalf("list = %s with %d points (started %d), want all %d starter points, none started", list.View, len(list.Data.Points), list.Data.Started, len(domain.StarterGrammar))
	}
	var masu japanese.GrammarListPoint
	for _, p := range list.Data.Points {
		if p.Key == "open-n5-masu" {
			masu = p
		}
	}
	if !masu.Drillable || masu.Title != "ます（禮貌現在式）" || masu.Meaning == "" || masu.Connection == "" || len(masu.Examples) != 2 || masu.Examples[0].Meaning != "我每天早上吃麵包。" {
		t.Fatalf("ます = %+v, want its Chinese explanation and both pack sentences", masu)
	}

	q := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=grammar&focus=open-n5-masu", nil)).Data
	form := url.Values{"kind": {"grammar"}, "key": {q.ItemKey}, "prefix": {q.Sentence.Prefix}, "suffix": {q.Sentence.Suffix}, "zh": {q.Sentence.Translation}, "picked": {q.Answer}}
	serve(t, h.handleAnswer, "/ui/api/answer", form)

	req := authenticatedTestRequest(http.MethodGet, "/ui/api/grammar", nil)
	req.Header.Set("X-Nihongo-Locale", "en")
	rec := httptest.NewRecorder()
	h.signedIn(page.Get)(rec, req)
	en := decodeEnvelope[japanese.GrammarListView](t, rec).Data
	if en.Started != 1 {
		t.Errorf("started = %d, want the practised point counted", en.Started)
	}
	for _, p := range en.Points {
		if p.Key == "open-n5-masu" && (!p.Started || p.Title != "ます (polite present)" || p.Examples[0].Meaning != "I eat bread every morning.") {
			t.Errorf("ます = %+v, want it started, in English", p)
		}
		if p.Key == "open-n5-desu" && (p.Drillable || p.Started || len(p.Examples) != 0) {
			t.Errorf("です = %+v, want a point with no pack sentences listed but not drillable", p)
		}
	}
}
