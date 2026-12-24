package reading

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

var testNewsSource = Source{
	ID:      "news",
	Name:    "News",
	URL:     "https://news.example.com/",
	FeedURL: "https://news.example.com/rss.xml",
}

func TestDefaultSourcesOnlyIncludeShippedSources(t *testing.T) {
	sources := DefaultSources()
	if len(sources) != 2 || sources[0].ID != "n5" || sources[1].ID != "globalvoices" {
		t.Fatalf("DefaultSources() = %+v, want n5 and globalvoices only", sources)
	}
}

func TestFeedRubyAndUntrustedMarkup(t *testing.T) {
	r := New(testNewsSource)
	data := []byte(`<rss><channel><item><title><![CDATA[<ruby>日本<rt>にほん</rt></ruby>のニュース]]></title><link>https://news.example.com/articles/test.html</link><pubDate>Tue, 17 Nov 26 16:50:00 +0900</pubDate><description><![CDATA[<p><ruby>日本<rp>（</rp><rt>にほん</rt><rp>）</rp></ruby>へ行く。次の文。</p><script>alert('bad')</script><iframe>hidden</iframe><p>&lt;img src=x onerror=alert(1)&gt; &amp; 安全。</p>]]></description></item></channel></rss>`)
	articles, err := r.parse(testNewsSource, data)
	if err != nil {
		t.Fatal(err)
	}
	a := articles[0]
	if a.Title != "日本のニュース" || a.Published.Year() != 2026 || len(a.Sentences) != 3 {
		t.Fatalf("article metadata or sentences wrong: %+v", a)
	}
	if a.Sentences[0][0].Text != "日本" || a.Sentences[0][0].Reading != "にほん" {
		t.Fatalf("ruby lost: %+v", a.Sentences[0])
	}
	if got := plainText(a.Sentences[2]); !strings.Contains(got, "<img src=x onerror=alert(1)>") || strings.Contains(got, "hidden") {
		t.Fatalf("escaped text not preserved: %q", got)
	}
	for _, line := range a.Sentences {
		if strings.Contains(plainText(line), "bad") {
			t.Fatal("script content leaked into reading")
		}
	}
}

func TestFeedRejectsInvalidArticlesAndDeduplicates(t *testing.T) {
	for _, tc := range []struct{ name, link, date string }{
		{"script URL", "javascript:alert(1)", "2026-11-17T00:00:00Z"},
		{"other origin", "https://example.com/a", "2026-11-17T00:00:00Z"},
		{"credentials", "https://someone@news.example.com/a", "2026-11-17T00:00:00Z"},
		{"missing date", "https://news.example.com/a", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fmt.Appendf(nil, `<rss><channel><item><title>記事</title><link>%s</link><pubDate>%s</pubDate><description>文。</description></item></channel></rss>`, tc.link, tc.date)
			if _, err := New(testNewsSource).parse(testNewsSource, data); err == nil {
				t.Fatal("invalid item accepted")
			}
		})
	}
	item := `<item><title>記事</title><link>https://news.example.com/a</link><pubDate>2026-11-17T00:00:00Z</pubDate><description>文。</description></item>`
	articles, err := New(testNewsSource).parse(testNewsSource, []byte(`<rss><channel>`+item+item+`</channel></rss>`))
	if err != nil || len(articles) != 1 {
		t.Fatalf("duplicate URLs not collapsed: %d, %v", len(articles), err)
	}
}

func TestArticleRevisionTracksOrderedPlainContent(t *testing.T) {
	r := New(testNewsSource)
	parse := func(t *testing.T, title, body string) Article {
		t.Helper()
		data := fmt.Appendf(nil, `<rss><channel><item><title>%s</title><link>https://news.example.com/a</link><pubDate>2026-11-17T00:00:00Z</pubDate><description><![CDATA[%s]]></description></item></channel></rss>`, title, body)
		articles, err := r.parse(testNewsSource, data)
		if err != nil {
			t.Fatal(err)
		}
		return articles[0]
	}
	original := parse(t, "記事", "<p>日本。</p><p>東京。</p>")
	for _, tc := range []struct {
		name, title, body string
		sameRevision      bool
	}{
		{"same content", "記事", "<p>日本。</p><p>東京。</p>", true},
		{"ruby change", "記事", "<p><ruby>日本<rt>にほん</rt></ruby>。</p><p>東京。</p>", true},
		{"title change", "新しい記事", "<p>日本。</p><p>東京。</p>", false},
		{"sentence change", "記事", "<p>日本。</p><p>京都。</p>", false},
		{"sentence reorder", "記事", "<p>東京。</p><p>日本。</p>", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			article := parse(t, tc.title, tc.body)
			if article.ID != original.ID || article.Revision == "" || (article.Revision == original.Revision) != tc.sameRevision {
				t.Fatalf("got ID %q revision %q, original ID %q revision %q", article.ID, article.Revision, original.ID, original.Revision)
			}
		})
	}
}

func TestGlobalVoicesContentAndReadings(t *testing.T) {
	data := []byte(`<rss xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel><item><title>科学</title><link>https://jp.globalvoices.org/2026/test/</link><pubDate>Tue, 17 Nov 2026 00:00:00 +0000</pubDate><dc:creator>作者・譯者</dc:creator><category>科学</category><description>短い概要。</description><content:encoded><![CDATA[<p>日本の科学。<img src="https://example.com/image.jpg"></p><p>東京へ行く。</p>]]></content:encoded></item></channel></rss>`)
	articles, err := New().parse(testSource(t, "globalvoices"), data)
	if err != nil {
		t.Fatal(err)
	}
	a := articles[0]
	if len(a.Sentences) != 2 || strings.TrimSpace(plainText(a.Sentences[0])) != "日本の科学。" || a.Authors[0] != "作者・譯者" {
		t.Fatalf("content or attribution lost: %+v", a)
	}
	foundReading := false
	for _, s := range a.Sentences[0] {
		foundReading = foundReading || s.Reading != ""
	}
	if !foundReading {
		t.Fatal("no dictionary readings added")
	}
}

func TestHTMLNestingAndDictionaryPreserveText(t *testing.T) {
	segments, err := parseHTML(`<p>日本<div>の科学。</div></p><p>東京へ。<img src="x"><br>次へ。</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(splitSentences(segments)) != 4 {
		t.Fatalf("HTML block boundaries lost: %+v", segments)
	}
	readings, err := New().addReadings(segments)
	if err != nil {
		t.Fatal(err)
	}
	if plainText(readings) != plainText(segments) {
		t.Fatalf("adding readings changed original text: %q != %q", plainText(readings), plainText(segments))
	}
}

func TestCacheRetainsLastGoodFeedAndBoundsRetries(t *testing.T) {
	calls, status := 0, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, `<rss><channel><item><title>記事</title><link>https://news.example.com/a</link><pubDate>2026-11-17T00:00:00Z</pubDate><description>文。</description></item></channel></rss>`)
	}))
	defer srv.Close()
	r := New(testNewsSource)
	r.feeds["news"].feed.Source.FeedURL = srv.URL
	first, err := r.Load(t.Context(), "news")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = r.Load(t.Context(), "news")
	if calls != 1 {
		t.Fatalf("cached load fetched again: %d calls", calls)
	}
	r.feeds["news"].nextFetch = time.Time{}
	status = http.StatusServiceUnavailable
	stale, err := r.Load(t.Context(), "news")
	if err == nil || !stale.Stale || stale.Warning == "" || stale.Articles[0].ID != first.Articles[0].ID {
		t.Fatalf("last good data lost: %+v, %v", stale, err)
	}
	_, _ = r.Load(t.Context(), "news")
	if calls != 2 {
		t.Fatal("failed source was retried without backoff")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Load(ctx, "news"); err == nil {
		t.Fatal("cancelled request ignored")
	}
}

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

type testReader func([]byte) (int, error)

func (reader testReader) Read(p []byte) (int, error) {
	return reader(p)
}

func TestCancelledRefreshLeavesSharedFeedAndRetryWindowUntouched(t *testing.T) {
	for _, tc := range []struct {
		name    string
		readErr error
	}{
		{"read fails", context.Canceled},
		{"read completes", io.EOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New(testNewsSource)
			cache := r.feeds["news"]
			cache.feed.Articles = []Article{{Title: "前の記事"}}
			cache.feed.FetchedAt = time.Now().Add(-time.Hour)
			cache.nextFetch = cache.feed.FetchedAt.Add(30 * time.Minute)
			previousFetch, previousRetry := cache.feed.FetchedAt, cache.nextFetch
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			feed := `<rss><channel><item><title>新しい記事</title><link>https://news.example.com/a</link><pubDate>2026-11-17T00:00:00Z</pubDate><description>文。</description></item></channel></rss>`
			calls := 0
			r.client.Transport = testTransport(func(_ *http.Request) (*http.Response, error) {
				calls++
				var body io.Reader = strings.NewReader(feed)
				if calls == 1 {
					body = io.MultiReader(body, testReader(func(_ []byte) (int, error) {
						cancel()
						return 0, tc.readErr
					}))
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
			})
			if _, err := r.Load(ctx, "news"); !errors.Is(err, context.Canceled) {
				t.Errorf("cancelled refresh returned %v", err)
			}
			if !cache.nextFetch.Equal(previousRetry) || !cache.feed.FetchedAt.Equal(previousFetch) ||
				cache.feed.Warning != "" || cache.feed.Stale || cache.feed.Articles[0].Title != "前の記事" {
				t.Fatalf("cancelled refresh mutated the shared cache: %+v, nextFetch %v", cache.feed, cache.nextFetch)
			}
			current, err := r.Load(t.Context(), "news")
			if err != nil || calls != 2 || current.Articles[0].Title != "新しい記事" {
				t.Fatalf("next caller could not refresh: %+v, calls %d, error %v", current, calls, err)
			}
		})
	}
}

func TestSplitTextKeepsQuotationsWhole(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"朝です。 起きます！\r\n\n学校へ行く", []string{"朝です。", "起きます！", "学校へ行く"}},
		{"「行きますか。」「はい、行きます。」", []string{"「行きますか。」", "「はい、行きます。」"}},
		{"「そうですか。」と言いました。帰りました。", []string{"「そうですか。」と言いました。", "帰りました。"}},
		{"『「本当？」』\n次。", []string{"『「本当？」』", "次。"}},
		{" \n　\n", nil},
	} {
		if got := SplitText(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("SplitText(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
