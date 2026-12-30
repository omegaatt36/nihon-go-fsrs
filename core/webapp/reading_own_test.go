package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const ownTextPath = "/ui/api/reading/own"

func saveOwn(t *testing.T, h *Handler, title, text string) string {
	t.Helper()
	got := decodeEnvelope[japanese.OwnTextSavedView](t, serve(t, pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"title": {title}, "text": {text}}))
	if got.View != "own_text" || got.Data.ID == "" {
		t.Fatalf("save = %+v, want the new article's id", got)
	}
	return got.Data.ID
}

func TestAPastedTextReadsLikeAnyArticle(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	read := func(query string) japanese.ReadingView {
		return decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?"+query, nil)).Data
	}
	if got := read("source=own"); len(got.Feed.Articles) != 0 || got.Feed.Source.ID != "own" {
		t.Fatalf("own texts before the first = %+v", got.Feed)
	}
	id := saveOwn(t, h, "", "毎朝、新聞を読みます。\r\n「学校へ行きますか。」と聞きました。")

	got := read("source=own&id=" + id)
	if got.Article == nil || got.Article.Title != "毎朝、新聞を読みます。" || len(got.Article.Sentences) != 2 {
		t.Fatalf("article = %+v, want two sentences named after the first", got.Article)
	}
	if got.ShadowEnabled {
		t.Error("a pasted text schedules shadowing, whose cards would outlive it")
	}
	ruby := false
	for _, s := range got.Article.Sentences[0] {
		ruby = ruby || s.Text == "新聞" && s.Reading == "しんぶん"
	}
	if !ruby {
		t.Errorf("first sentence = %+v, want readings from the dictionary", got.Article.Sentences[0])
	}
	if known := got.Known[id]; known.Words == 0 || known.New == 0 {
		t.Errorf("known words = %+v, want its words counted", known)
	}
	next := decodeEnvelope[japanese.KnownWordsView](t, serve(t, pageHandler(t, h, "POST reading/learn-next"), "/ui/api/reading/learn-next", url.Values{"source": {"own"}, "id": {id}, "mark": {domain.MarkNext}})).Data
	if next.New != 0 || len(next.Next) == 0 {
		t.Errorf("after learning next = %+v, want every new word queued", next)
	}

	for range 2 {
		serve(t, pageHandler(t, h, "POST reading/own/delete"), ownTextPath+"/delete", url.Values{"id": {id}})
	}
	if got := read("source=own"); len(got.Feed.Articles) != 0 {
		t.Errorf("articles after deleting = %+v", got.Feed.Articles)
	}
}

func TestOwnTextSaysWhatToChange(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	for _, tc := range []struct{ name, title, text, want string }{
		{"no Japanese", "", "今天天氣很好。", "沒有假名"},
		{"empty", "", " \n", "沒有假名"},
		{"too long", "", strings.Repeat("あ。", learner.OwnTextMaxRunes/2+1), "文章太長"},
		{"far too long", "", strings.Repeat("あ", 20*learner.OwnTextMaxRunes), "文章太長"},
		{"long title", strings.Repeat("あ", learner.OwnTextTitleMaxRunes+1), "朝です。", "標題太長"},
		{"long sentence", "", "朝です。" + strings.Repeat("あ", learner.OwnTextLineMaxRunes+1), "第 2 句"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := serveStatus(pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"title": {tc.title}, "text": {tc.text}})
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("status %d, body %s; want 422 saying %q", rec.Code, rec.Body, tc.want)
			}
		})
	}
	for range learner.OwnTextLimit {
		saveOwn(t, h, "朝", "朝です。")
	}
	if rec := serveStatus(pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"text": {"朝です。"}}); rec.Code != http.StatusConflict {
		t.Errorf("a text over the limit: status %d, want 409", rec.Code)
	}
}

func TestGuestsKeepNoTexts(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	putSession(t, h.sessions, "test-session", -7)
	if rec := serveStatus(pageHandler(t, h, "POST reading/own"), ownTextPath, url.Values{"text": {"朝です。"}}); rec.Code != http.StatusForbidden {
		t.Errorf("a guest's text: status %d, want 403", rec.Code)
	}
	got := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading", nil)).Data
	for _, s := range got.Sources {
		if s.ID == "own" {
			t.Error("a guest is offered own texts")
		}
	}
}
