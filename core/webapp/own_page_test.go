package webapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

func newOwnPageHandler(t *testing.T) *Handler {
	t.Helper()
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord)
	h, err := newHandler(Params{
		Language: englishForMandarin, Scheduler: h.scheduler, Courses: store, DevMode: true,
		Drills: []study.ItemKind{drill.KindLessonWord}, Allowlist: NewAllowlist(""), Sessions: NewSessionStore(newMemorySessionRepo()),
		LanguageParts: func(host webpart.Host) webpart.Parts {
			page := passage.OwnPage{
				Host: host,
				Texts: passage.OwnTexts{
					Host: host, Store: store, PerMinute: 10, TitleLength: 8,
					Split: func(text string) []string { return strings.SplitAfter(text, ". ") },
					Problem: func(r *http.Request, text string) string {
						if text == "" {
							return "nothing to read"
						}
						return ""
					},
				},
				Words: func(_ context.Context, _ int64, sentence string) ([]passage.Word, error) {
					if !strings.Contains(sentence, "cat") {
						return nil, nil
					}
					return []passage.Word{{Surface: "cats", Text: "cat", Summary: "貓"}}, nil
				},
			}
			return webpart.Parts{Pages: []webpart.Page{page.Page()}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	return h
}

func TestALanguageWithOnlyTheLearnersTexts(t *testing.T) {
	h := newOwnPageHandler(t)
	read := func(query string) passage.View {
		got := decodeEnvelope[passage.View](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading"+query, nil))
		if got.View != "reading" {
			t.Fatalf("view = %q", got.View)
		}
		return got.Data
	}
	if v := read(""); len(v.Sources) != 1 || v.Sources[0].ID != passage.OwnSourceID || len(v.Feed.Articles) != 0 || v.AIAllowed {
		t.Fatalf("first visit = %+v, want the learner's own texts and nothing in them", v)
	}
	saved := decodeEnvelope[passage.SavedText](t, serve(t, pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"text": {"Two cats sleep. One eats."}})).Data
	v := read("?id=" + saved.ID)
	if v.Article == nil || v.Article.Title != "Two cats…" || v.Article.Minutes != 3 || len(v.Article.Sentences) != 2 || v.Article.SavedPct != nil {
		t.Fatalf("article = %+v, want two sentences named after the first", v.Article)
	}
	if v.Feed.Articles[0].Sentences != nil {
		t.Error("the list carries the sentences")
	}
	words := func(text string) []passage.Word {
		return decodeEnvelope[passage.Words](t, serve(t, pageHandler(t, h, "GET reading/words"), "/ui/api/reading/words?text="+url.QueryEscape(text), nil)).Data.Words
	}
	if got := words("Two cats sleep."); len(got) != 1 || got[0].Text != "cat" {
		t.Errorf("words = %+v", got)
	}
	if got := words("One eats."); got == nil || len(got) != 0 {
		t.Errorf("words = %#v, want an empty list", got)
	}
	for path, want := range map[string]int{"reading?id=own-99": http.StatusNotFound, "reading/words?text=": http.StatusBadRequest} {
		name, _, _ := strings.Cut(path, "?")
		if rec := serveStatus(pageHandler(t, h, "GET "+name), "/ui/api/"+path, nil); rec.Code != want {
			t.Errorf("%s: status %d, want %d", path, rec.Code, want)
		}
	}
	if rec := serveStatus(pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"text": {" "}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "nothing to read") {
		t.Errorf("empty text: status %d, body %s", rec.Code, rec.Body)
	}
	serve(t, pageHandler(t, h, "POST reading/own/delete"), ownTextPath+"/delete", url.Values{"id": {saved.ID}})
	if v := read(""); len(v.Feed.Articles) != 0 {
		t.Errorf("articles after deleting = %+v", v.Feed.Articles)
	}
}

func TestTheTutorReadsTheLearnersTexts(t *testing.T) {
	h := newOwnPageHandler(t)
	gemini := newFakeGemini(t, http.StatusOK, geminiTextReply(t, "兩隻貓在睡覺。"))
	h.ai = testAI(t, gemini, newFakeAIUsage(), nil)
	saved := decodeEnvelope[passage.SavedText](t, serve(t, pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"text": {"Two cats sleep. One eats."}})).Data
	v := decodeEnvelope[passage.View](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?id="+saved.ID, nil)).Data
	if !v.AIAllowed {
		t.Fatal("the tutor is off")
	}
	ask := func(revision string) int {
		return serveStatus(pageHandler(t, h, "POST reading/ask"), "/ui/api/reading/ask", url.Values{"source": {"own"}, "id": {saved.ID}, "revision": {revision}, "sentence": {"0"}, "question": {"什麼意思？"}}).Code
	}
	if code := ask("old"); code != http.StatusConflict {
		t.Errorf("status %d for a changed article, want 409", code)
	}
	if code := ask(v.Article.Revision); code != http.StatusOK || !strings.Contains(modelPrompt(t, gemini), "Two cats sleep.") {
		t.Errorf("status %d, prompt %s", code, modelPrompt(t, gemini))
	}
}

func TestGuestsSeeNoOwnTextsPage(t *testing.T) {
	h := newOwnPageHandler(t)
	for _, p := range h.pages {
		rec := serveStatus(func(w http.ResponseWriter, r *http.Request) { p.Get(w, r, -1) }, "/ui/api/reading", nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("status %d, want 403", rec.Code)
		}
	}
}
