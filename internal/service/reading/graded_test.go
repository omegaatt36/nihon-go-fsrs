package reading

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func testSource(t *testing.T, id string) Source {
	t.Helper()
	for _, source := range DefaultSources() {
		if source.ID == id {
			return source
		}
	}
	t.Fatalf("no source %q", id)
	return Source{}
}

func TestGradedArticles(t *testing.T) {
	articles, err := gradedArticles()
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 12 {
		t.Fatalf("want one passage per book 1 lesson, got %d", len(articles))
	}
	ids := map[string]bool{}
	for i, a := range articles {
		if a.Lesson != i+1 || ids[a.ID] || a.Title == "" || a.Revision == "" || a.Minutes < 1 || a.Authors == nil {
			t.Fatalf("passage %d metadata wrong: %+v", i+1, a)
		}
		ids[a.ID] = true
		if len(a.Sentences) < 8 || len(a.Translations) != len(a.Sentences) || len(a.TranslationsEN) != len(a.Sentences) || len(a.CategoriesEN) != len(a.Categories) {
			t.Fatalf("lesson %d: %d sentences, %d zh translations, %d en translations, %d en categories", a.Lesson, len(a.Sentences), len(a.Translations), len(a.TranslationsEN), len(a.CategoriesEN))
		}
		for idx, en := range a.TranslationsEN {
			if strings.TrimSpace(en) == "" {
				t.Fatalf("lesson %d sentence %d: empty EN translation", a.Lesson, idx)
			}
		}
		for _, sentence := range a.Sentences {
			for _, s := range sentence {
				if strings.ContainsAny(s.Text, " []") || s.Text == "" {
					t.Fatalf("lesson %d: markup leaked into %q", a.Lesson, plainText(sentence))
				}
				// Every kanji carries furigana, and readings are hiragana.
				if s.Reading == "" && strings.ContainsFunc(s.Text, isHan) {
					t.Fatalf("lesson %d: %q has no reading in %q", a.Lesson, s.Text, plainText(sentence))
				}
				if s.Reading != "" && strings.ContainsFunc(s.Reading, func(r rune) bool { return !unicode.Is(unicode.Hiragana, r) }) {
					t.Fatalf("lesson %d: reading %q is not hiragana", a.Lesson, s.Reading)
				}
			}
		}
	}
}

func isHan(r rune) bool { return unicode.Is(unicode.Han, r) }

type failTransport struct{}

func (failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("network must not be used")
}

func TestGradedSourceLoadsWithoutNetwork(t *testing.T) {
	r := New()
	r.client = &http.Client{Transport: failTransport{}}
	for range 2 {
		feed, err := r.Load(t.Context(), "n5")
		if err != nil || len(feed.Articles) != 12 || !feed.FetchedAt.IsZero() || feed.Stale || feed.Warning != "" {
			t.Fatalf("graded feed: %v %+v", err, feed)
		}
	}
	if got := domain.ParseRuby("台湾[たいわん] 人[じん]です。"); plainText(got) != "台湾人です。" {
		t.Fatalf("ruby markup: %+v", got)
	}
	if DefaultSources()[0].ID != "n5" {
		t.Fatal("graded passages should be the first source for beginners")
	}
}

func TestReadingForScoring(t *testing.T) {
	r := New()
	for _, tc := range []struct {
		text, want string
		known      bool
	}{
		{"私は学生です。", "わたしわがくせいです", true},
		{"学校へ行きます。", "がっこうえいきます", true},
		{"コーヒーを飲みます", "こーひーをのみます", true},
		{"ABCです", "ABCです", false},
	} {
		got, known, err := r.Reading(tc.text)
		if err != nil || got != tc.want || known != tc.known {
			t.Errorf("Reading(%q) = %q %v %v, want %q %v", tc.text, got, known, err, tc.want, tc.known)
		}
	}
}
