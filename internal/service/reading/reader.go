package reading

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const maxFeedBytes = 2 << 20

var ErrSource = errors.New("unknown reading source")

type Source struct {
	ID       string
	Name     string
	URL      string
	FeedURL  string
	License  string
	Notice   string
	AutoRuby bool
	// Graded marks passages that are never fetched: the built-in ones and a
	// learner's textbook sentences.
	Graded bool
}

// DefaultSources returns the reading sources shipped with the application:
// the built-in N5 graded passages and Global Voices Japanese (CC BY 3.0).
func DefaultSources() []Source {
	return []Source{
		{ID: "n5", Name: "N5 分級短文", License: "nihon-go-fsrs 原創短文", Graded: true, Notice: "循序漸進的 N5 分級短文，從基礎句型開始，可以打開中文翻譯對照。"},
		{ID: "globalvoices", Name: "Global Voices 日本語", URL: "https://jp.globalvoices.org/", FeedURL: "https://jp.globalvoices.org/feed/", License: "CC BY 3.0", AutoRuby: true, Notice: "原文保留；ふりがな由字典自動產生，人名、地名等讀音可能有誤。更新不固定，請留意文章日期。"},
	}
}

type Article struct {
	ID           string
	Revision     string
	Title        string
	URL          string
	Published    time.Time
	Authors      []string
	Categories   []string
	CategoriesEN []string `json:",omitempty"`
	Sentences    [][]domain.RubySegment
	Minutes      int
	// Lesson is the textbook lesson a graded passage is written for; zero for news.
	Lesson int
	// Names lists the names in a graded passage that the dictionary takes for
	// ordinary words, such as a made-up school's.
	Names []string `json:"-"`
	// ByAI marks a text the AI wrote, which can hold mistakes.
	ByAI bool `json:",omitempty"`
	// SavedPct is the share of its words the learner had mastered when they saved
	// a text of their own; nil when that was not measured.
	SavedPct *int `json:",omitempty"`
	// Translations holds one Chinese line per sentence of a graded passage.
	Translations   []string
	TranslationsEN []string `json:",omitempty"`
}

type Feed struct {
	Source    Source
	Articles  []Article
	FetchedAt time.Time
	Stale     bool
	Warning   string
}

type cachedFeed struct {
	mu        sync.Mutex
	feed      Feed
	nextFetch time.Time
}

type Reader struct {
	client  *http.Client
	sources []Source
	feeds   map[string]*cachedFeed
	once    sync.Once
	tokens  *tokenizer.Tokenizer
	tokErr  error
}

// New builds a Reader configured with DefaultSources plus any valid extra RSS
// sources from a data pack. Extra sources cannot override built-in IDs and are
// always treated as remote feeds (Graded=false).
func New(extra ...Source) *Reader {
	return newReader(DefaultSources(), extra)
}

// NewFeeds builds a Reader with only the extra RSS sources, for a study
// language the built-in Japanese passages and feeds do not fit.
func NewFeeds(extra ...Source) *Reader {
	return newReader(nil, extra)
}

func newReader(sources, extra []Source) *Reader {
	seen := make(map[string]bool, len(sources)+len(extra))
	for _, s := range sources {
		seen[s.ID] = true
	}
	for _, s := range extra {
		s.ID = strings.TrimSpace(s.ID)
		if s.ID == "" || seen[s.ID] {
			continue
		}
		if !validRemoteURL(s.URL) || !validRemoteURL(s.FeedURL) {
			continue
		}
		s.Graded = false
		seen[s.ID] = true
		sources = append(sources, s)
	}
	feeds := make(map[string]*cachedFeed, len(sources))
	for _, source := range sources {
		feed := Feed{Source: source, Articles: []Article{}}
		if source.Graded {
			if articles, err := gradedArticles(); err == nil {
				feed.Articles = articles
			} else {
				feed.Warning = "內建短文讀取失敗。"
			}
		}
		feeds[source.ID] = &cachedFeed{feed: feed}
	}
	return &Reader{
		client:  &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
		sources: sources,
		feeds:   feeds,
	}
}

// Sources returns the configured reading sources in display order.
func (r *Reader) Sources() []Source {
	if r == nil {
		return DefaultSources()
	}
	out := make([]Source, len(r.sources))
	copy(out, r.sources)
	return out
}

func validRemoteURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// One cache per fixed source bounds outbound traffic and retains the last good feed.
func (r *Reader) Load(ctx context.Context, source string) (Feed, error) {
	cache, ok := r.feeds[source]
	if !ok {
		return Feed{}, ErrSource
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Feed{}, err
	}
	if cache.feed.Source.Graded || time.Now().Before(cache.nextFetch) {
		return cache.feed, nil
	}
	articles, err := r.fetch(ctx, cache.feed.Source)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Feed{}, ctxErr
	}
	if err != nil {
		cache.nextFetch = time.Now().Add(5 * time.Minute)
		cache.feed.Stale = !cache.feed.FetchedAt.IsZero()
		cache.feed.Warning = "來源暫時無法更新，請稍後重試。"
		return cache.feed, err
	}
	cache.feed = Feed{Source: cache.feed.Source, Articles: articles, FetchedAt: time.Now()}
	cache.nextFetch = time.Now().Add(30 * time.Minute)
	return cache.feed, nil
}

func (r *Reader) fetch(ctx context.Context, source Source) ([]Article, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.FeedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "nihon-go-fsrs/reading (personal Japanese learning; RSS)")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch reading feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("reading feed status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil || len(data) > maxFeedBytes {
		return nil, fmt.Errorf("reading feed unreadable or exceeds size limit")
	}
	return r.parse(source, data)
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	Published   string   `xml:"pubDate"`
	Creator     []string `xml:"creator"`
	Author      []string `xml:"author"`
	Categories  []string `xml:"category"`
	Description string   `xml:"description"`
	Content     string   `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
}

func (r *Reader) parse(source Source, data []byte) ([]Article, error) {
	var rss struct {
		Items []rssItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(data, &rss); err != nil {
		return nil, fmt.Errorf("parse reading RSS: %w", err)
	}
	articles := make([]Article, 0, min(len(rss.Items), 50))
	seen := make(map[string]bool)
	for _, item := range rss.Items[:min(len(rss.Items), 50)] {
		u, err := url.Parse(strings.TrimSpace(item.Link))
		origin, _ := url.Parse(source.URL)
		if err != nil || u.Scheme != "https" || u.Host != origin.Host || u.User != nil || seen[u.String()] {
			continue
		}
		published := parseDate(item.Published)
		if published.IsZero() {
			continue
		}
		body := item.Content
		if body == "" {
			body = item.Description
		}
		if len(body) > 128<<10 {
			continue
		}
		segments, err := parseHTML(body)
		if err != nil {
			continue
		}
		titleSegments, err := parseHTML(item.Title)
		title := strings.TrimSpace(plainText(titleSegments))
		if err != nil || title == "" {
			continue
		}
		if source.AutoRuby {
			segments, err = r.addReadings(segments)
			if err != nil {
				return nil, err
			}
		}
		lines := splitSentences(segments)
		if len(lines) == 0 {
			continue
		}
		id := sha256.Sum256([]byte(u.String()))
		authors := append([]string{}, item.Creator...)
		authors = append(authors, item.Author...)
		articles = append(articles, Article{
			ID: hex.EncodeToString(id[:12]), Revision: articleRevision(title, lines), Title: title, URL: u.String(),
			Published: published, Authors: authors, Categories: item.Categories,
			Sentences: lines, Minutes: Minutes(utf8.RuneCountInString(plainText(segments))),
		})
		seen[u.String()] = true
	}
	if len(articles) == 0 {
		return nil, fmt.Errorf("reading feed contains no usable articles")
	}
	return articles, nil
}

// Minutes estimates how long a text of that many characters takes to read.
func Minutes(runes int) int { return max(1, (runes+299)/300) }

func articleRevision(title string, sentences [][]domain.RubySegment) string {
	sum := sha256.New()
	_, _ = fmt.Fprintf(sum, "%q\n", title)
	for _, sentence := range sentences {
		_, _ = fmt.Fprintf(sum, "%q\n", plainText(sentence))
	}
	return hex.EncodeToString(sum.Sum(nil)[:12])
}

func parseDate(value string) time.Time {
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, time.RFC3339, "Mon, 02 Jan 06 15:04:05 -0700"} {
		if date, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return date
		}
	}
	return time.Time{}
}

func (r *Reader) tokenizer() (*tokenizer.Tokenizer, error) {
	r.once.Do(func() { r.tokens, r.tokErr = tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos()) })
	if r.tokErr != nil {
		return nil, fmt.Errorf("initialize reading dictionary: %w", r.tokErr)
	}
	return r.tokens, nil
}

func (r *Reader) addReadings(segments []domain.RubySegment) ([]domain.RubySegment, error) {
	tokens, err := r.tokenizer()
	if err != nil {
		return nil, err
	}
	out := make([]domain.RubySegment, 0, len(segments))
	for _, s := range segments {
		if s.Reading != "" {
			out = append(out, s)
			continue
		}
		for _, token := range tokens.Tokenize(s.Text) {
			segment := domain.RubySegment{Text: token.Surface}
			if strings.ContainsFunc(token.Surface, func(c rune) bool { return unicode.Is(unicode.Han, c) }) {
				if reading, ok := token.Reading(); ok && reading != "*" {
					segment.Reading = toHiragana(reading)
				}
			}
			out = append(out, segment)
		}
	}
	return out, nil
}

// Ruby splits text into ruby segments, giving each word written with kanji
// its hiragana reading from the dictionary.
func (r *Reader) Ruby(text string) ([]domain.RubySegment, error) {
	return r.addReadings([]domain.RubySegment{{Text: text}})
}

func toHiragana(katakana string) string {
	return strings.Map(func(c rune) rune {
		if c >= 'ァ' && c <= 'ヶ' {
			return c - 0x60
		}
		return c
	}, katakana)
}

// Lemma is one content word of a sentence: its text as written, its
// dictionary form, and the hiragana reading of the written text.
type Lemma struct {
	Surface string
	Base    string
	Reading string
	// Proper marks a proper noun, such as a person's or a place's name.
	Proper bool
}

// Lemmas lists the content words of text in order, leaving out particles,
// auxiliaries, symbols, numbers, suffixes and dependent words such as the こと of 〜こと.
func (r *Reader) Lemmas(text string) ([]Lemma, error) {
	tokens, err := r.tokenizer()
	if err != nil {
		return nil, err
	}
	var out []Lemma
	for _, token := range tokens.Tokenize(text) {
		pos := token.POS()
		if len(pos) == 0 || skipPOS(pos) {
			continue
		}
		lemma := Lemma{Surface: token.Surface, Base: token.Surface, Proper: len(pos) > 1 && pos[1] == "固有名詞"}
		if base, ok := token.BaseForm(); ok && base != "*" {
			lemma.Base = base
		}
		if reading, ok := token.Reading(); ok && reading != "*" {
			lemma.Reading = toHiragana(reading)
		}
		out = append(out, lemma)
	}
	return out, nil
}

func skipPOS(pos []string) bool {
	switch pos[0] {
	case "助詞", "助動詞", "記号", "フィラー", "その他":
		return true
	}
	if len(pos) > 1 {
		switch pos[1] {
		case "非自立", "数", "接尾":
			return true
		}
	}
	return false
}

// Reading returns the hiragana that text sounds like, for scoring a learner
// who reads it aloud: the particles は and へ read わ and え. It reports false
// when a word's reading is unknown, such as a number or a Latin word.
func (r *Reader) Reading(text string) (string, bool, error) {
	tokens, err := r.tokenizer()
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	known := true
	for _, token := range tokens.Tokenize(text) {
		pos := token.POS()
		if len(pos) > 0 && pos[0] == "記号" {
			continue
		}
		reading, ok := token.Reading()
		if !ok || reading == "*" {
			if strings.ContainsFunc(token.Surface, func(c rune) bool { return !unicode.In(c, unicode.Hiragana, unicode.Katakana) && c != 'ー' }) {
				known = false
			}
			reading = token.Surface
		}
		if len(pos) > 0 && pos[0] == "助詞" {
			switch token.Surface {
			case "は":
				reading = "わ"
			case "へ":
				reading = "え"
			}
		}
		b.WriteString(toHiragana(reading))
	}
	return b.String(), known, nil
}
