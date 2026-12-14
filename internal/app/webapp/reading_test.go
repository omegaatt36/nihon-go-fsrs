package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestReadingRequiresAuthentication(t *testing.T) {
	h := newTestHandler(t)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	for _, route := range []struct{ method, path string }{{"GET", "/ui/api/reading"}, {"POST", "/ui/api/reading/ask"}, {"GET", "/ui/api/reading/words?text=x"}} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(route.method, route.path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status %d", route.path, rec.Code)
		}
	}
}

func TestReadingUnknownSourceAndNoKey(t *testing.T) {
	h := newTestHandler(t)
	h.devMode = true
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/ui/api/reading?source=unknown", http.StatusBadRequest},
		{"POST", "/ui/api/reading/ask", http.StatusForbidden},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		signIn(h, req, 0)
		rec := httptest.NewRecorder()
		if tc.method == "GET" {
			h.handleReading(rec, req)
		} else {
			h.handleReadingAsk(rec, req)
		}
		if rec.Code != tc.status {
			t.Fatalf("%s: %d, %s", tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestReadingTutorUsesServerArticleContext(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"candidates":[{"content":{"parts":[{"text":"private reasoning","thought":true},{"text":"這裡的「は」提示主題。"}]}}]}`)
	h := newLiveTestHandler(t, true, "", gemini)
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"
	feedData := `<rss><channel><item><title>日本</title><link>https://news.example.com/a</link><pubDate>2026-11-17T00:00:00Z</pubDate><description><![CDATA[<p>日本は秋です。紅葉がきれいです。</p>]]></description></item></channel></rss>`
	// The source service uses fixed URLs; intercept its requests without opening a network port.
	original := http.DefaultTransport
	http.DefaultTransport = liveTransportFunc(func(_ *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		_, _ = w.WriteString(feedData)
		return w.Result(), nil
	})
	t.Cleanup(func() { http.DefaultTransport = original })
	h.reading = reading.New(reading.Source{
		ID:      "news",
		Name:    "News",
		URL:     "https://news.example.com/",
		FeedURL: "https://news.example.com/rss.xml",
	})
	feed, err := h.reading.Load(t.Context(), "news")
	if err != nil {
		t.Fatal(err)
	}
	articleID := feed.Articles[0].ID
	var revision string
	for _, detail := range []bool{false, true} {
		path := "/ui/api/reading?source=news"
		if detail {
			path += "&id=" + articleID
		}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		signIn(h, req, 0)
		rec := httptest.NewRecorder()
		h.handleReading(rec, req)
		var view struct {
			View string
			Data readingView
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("reading page: %d %s (%v)", rec.Code, rec.Body.String(), err)
		}
		if !view.Data.AIAllowed || len(view.Data.Feed.Articles[0].Sentences) != 0 {
			t.Fatal("list payload includes article bodies or AI was incorrectly disabled")
		}
		if detail && (view.Data.Article == nil || len(view.Data.Article.Sentences) != 2) {
			t.Fatal("list rendering mutated cached article content")
		}
		if detail {
			revision = view.Data.Article.Revision
		}
	}
	post := func(t *testing.T, body url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/ui/api/reading/ask", strings.NewReader(body.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		signIn(h, req, 0)
		rec := httptest.NewRecorder()
		h.handleReadingAsk(rec, req)
		return rec
	}
	body := url.Values{"source": {"news"}, "id": {articleID}, "revision": {revision}, "sentence": {"0"}, "question": {"這裡的は是什麼意思？"}, "context": {"forged content"}}
	rec := post(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var response apiView
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.View != "reading_answer" || strings.Contains(rec.Body.String(), "reasoning") || strings.Contains(rec.Body.String(), "secret-key") {
		t.Fatalf("bad answer: %s", rec.Body.String())
	}
	requestBody, _ := json.Marshal(gemini.gotBody)
	if !strings.Contains(string(requestBody), "日本は秋です") || strings.Contains(string(requestBody), "forged content") || gemini.gotKey != "secret-key" {
		t.Fatalf("context not reconstructed or key missing: %s", requestBody)
	}
	for _, tc := range []struct {
		name, sentence, id, revision string
		status                       int
	}{
		{"invalid index", "-1", articleID, revision, http.StatusBadRequest},
		{"out of range", "9999", articleID, revision, http.StatusNotFound},
		{"forged article", "0", "not-an-article", revision, http.StatusNotFound},
		{"missing revision", "0", articleID, "", http.StatusConflict},
		{"stale revision", "0", articleID, "previous-article-revision", http.StatusConflict},
		{"stale revision with old index", "9999", articleID, "previous-article-revision", http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body.Set("sentence", tc.sentence)
			body.Set("id", tc.id)
			if tc.revision == "" {
				body.Del("revision")
			} else {
				body.Set("revision", tc.revision)
			}
			rec := post(t, body)
			if rec.Code != tc.status {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			if tc.status == http.StatusConflict && !strings.Contains(rec.Body.String(), "重新載入") {
				t.Fatalf("revision conflict has no recovery action: %s", rec.Body.String())
			}
		})
	}
	if h.readingTutor.global.hits["reading"].n != 1 || h.readingTutor.users.hits["0"].n != 1 {
		t.Error("invalid requests consumed quota")
	}
	if revision == "" {
		t.Error("article detail omitted its revision")
	}
	body.Set("id", articleID)
	body.Set("revision", revision)
	body.Set("sentence", "0")
	for _, tc := range []struct {
		name, question string
		status         int
	}{
		{"Chinese question at limit", strings.Repeat("詞", 500), http.StatusOK},
		{"supplementary characters at limit", strings.Repeat("𠮷", 500), http.StatusOK},
		{"question over limit", strings.Repeat("詞", 501), http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body.Set("question", tc.question)
			rec := post(t, body)
			if rec.Code != tc.status {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
	body.Set("question", "這裡的は是什麼意思？")
	h.devMode = false
	rec = post(t, body)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unrestricted production user could spend credits: %d", rec.Code)
	}
	h.devMode = true
	h.readingTutor.global.limit = 1
	rec = post(t, body)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("quota did not block request: %d", rec.Code)
	}
}

func TestReadingDefaultsToGradedPassages(t *testing.T) {
	h := newTestHandler(t)
	for _, path := range []string{"/ui/api/reading", "/ui/api/reading?source=n5&id=n5-04"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		signIn(h, req, 0)
		rec := httptest.NewRecorder()
		h.handleReading(rec, req)
		var view struct{ Data readingView }
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s (%v)", path, rec.Code, rec.Body.String(), err)
		}
		feed := view.Data.Feed
		if feed.Source.ID != "n5" || len(feed.Articles) != 12 || feed.Articles[0].Lesson != 1 {
			t.Fatalf("%s: graded feed wrong: %+v", path, feed.Source)
		}
		if feed.Articles[3].Sentences != nil || feed.Articles[3].Translations != nil {
			t.Fatalf("%s: list payload includes passage bodies", path)
		}
		if a := view.Data.Article; a != nil && (a.Lesson != 4 || len(a.Translations) == 0 || len(a.Translations) != len(a.Sentences)) {
			t.Fatalf("passage detail lacks translations: %+v", a)
		}
	}
}
