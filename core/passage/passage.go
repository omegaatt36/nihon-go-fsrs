// Package passage is reading in the language taught: the texts to read, the words in them, and the
// texts a learner saved for themselves. A language brings its sources, its dictionary and how it
// cuts a text into sentences.
package passage

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
)

// Source is where articles come from. Graded sources are not news: the browser app offers no topics
// and no reload for them.
type Source struct {
	ID       string
	Name     string
	URL      string
	FeedURL  string
	License  string
	Notice   string
	AutoRuby bool
	Graded   bool
}

// Article is one text to read. Revision changes with its sentences, and Names are the words that are
// names in it.
type Article struct {
	ID             string
	Revision       string
	Title          string
	URL            string
	Published      time.Time
	Authors        []string
	Categories     []string
	CategoriesEN   []string `json:",omitempty"`
	Sentences      [][]language.RubySegment
	Minutes        int
	Lesson         int
	Names          []string `json:"-"`
	ByAI           bool     `json:",omitempty"`
	SavedPct       *int     `json:",omitempty"`
	Translations   []string
	TranslationsEN []string `json:",omitempty"`
}

// Feed is the articles of a source. Stale ones were kept from an earlier fetch.
type Feed struct {
	Source    Source
	Articles  []Article
	FetchedAt time.Time
	Stale     bool
	Warning   string
}

// Listed is the feed for a list of articles, without their sentences.
func (f Feed) Listed() Feed {
	f.Articles = append([]Article{}, f.Articles...)
	for i := range f.Articles {
		f.Articles[i].Sentences = nil
		f.Articles[i].Translations = nil
		f.Articles[i].TranslationsEN = nil
	}
	return f
}

// Revision is a fingerprint of the sentences.
func Revision(sentences [][]language.RubySegment) string {
	sum := sha256.New()
	for _, sentence := range sentences {
		_, _ = fmt.Fprintf(sum, "%q\n", plain(sentence))
	}
	return hex.EncodeToString(sum.Sum(nil)[:12])
}

func plain(segments []language.RubySegment) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteString(s.Text)
	}
	return b.String()
}
