package passage

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

// OwnSourceID is the source of the texts a learner saved.
const OwnSourceID = "own"

const ownArticlePrefix = OwnSourceID + "-"

// OwnSource is the source of the texts a learner saved.
var OwnSource = Source{ID: OwnSourceID, Graded: true}

// OwnTexts keeps the texts a learner pasted, each for its own learner only. The Store may be nil,
// which keeps none.
type OwnTexts struct {
	Host  webpart.Renderer
	Store learner.OwnTextStore
	// Split cuts a text into sentences.
	Split func(text string) []string
	// Problem says why a text cannot be read, in the language of the interface, or is empty.
	Problem func(r *http.Request, text string) string
	// KnownPct is how much of an article the learner knows, and may be left out.
	KnownPct func(ctx context.Context, userID int64, a Article) *int
	// PerMinute is how many characters a learner reads in a minute, and TitleLength how many of the
	// first sentence name a text without a title.
	PerMinute   int
	TitleLength int
}

// Keeps reports whether the learner can save texts.
func (o OwnTexts) Keeps(userID int64) bool {
	return o.Store != nil && userID >= 0
}

// Article is a saved text as an article.
func (o OwnTexts) Article(t learner.OwnText) Article {
	a := Article{
		ID: ownArticlePrefix + strconv.FormatInt(t.ID, 10), Title: t.Title, Published: t.Created, Authors: []string{},
		Translations: t.Meanings, ByAI: t.ByAI, SavedPct: t.KnownPct,
	}
	runes := 0
	for _, sentence := range t.Sentences {
		a.Sentences = append(a.Sentences, []language.RubySegment{{Text: sentence}})
		runes += utf8.RuneCountInString(sentence)
	}
	a.Minutes = max(1, (runes+o.PerMinute-1)/o.PerMinute)
	a.Revision = Revision(a.Sentences)
	return a
}

// Feed is every text the learner saved.
func (o OwnTexts) Feed(ctx context.Context, userID int64) (Feed, error) {
	feed := Feed{Source: OwnSource, Articles: []Article{}}
	texts, err := o.Store.OwnTexts(ctx, userID)
	if err != nil {
		return feed, fmt.Errorf("load own texts: %w", err)
	}
	for _, t := range texts {
		feed.Articles = append(feed.Articles, o.Article(t))
	}
	return feed, nil
}

// Requests are what the reading page asks for to save and delete texts.
func (o OwnTexts) Requests() []webpart.Request {
	return []webpart.Request{
		{Method: http.MethodPost, Path: "reading/own", Serve: o.save},
		{Method: http.MethodPost, Path: "reading/own/delete", Serve: o.delete},
	}
}

// RenderGuest says that a guest cannot keep texts.
func (o OwnTexts) RenderGuest(w http.ResponseWriter, r *http.Request) {
	webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r, "Guest mode cannot keep texts. Please sign in first.", "訪客模式不能保存文章，請先登入。"))
}

func (o OwnTexts) save(w http.ResponseWriter, r *http.Request, userID int64) {
	if !o.Keeps(userID) {
		o.RenderGuest(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10*(learner.OwnTextMaxRunes+learner.OwnTextTitleMaxRunes))
	text, problem := learner.OwnText{}, tooLong(r)
	if err := r.ParseForm(); err == nil {
		text, problem = o.pasted(r, r.PostFormValue("title"), r.PostFormValue("text"))
	}
	if problem != "" {
		webpart.RenderUserError(w, r, http.StatusUnprocessableEntity, problem)
		return
	}
	o.Save(w, r, userID, text)
}

func (o OwnTexts) pasted(r *http.Request, title, text string) (learner.OwnText, string) {
	title, text = strings.Join(strings.Fields(title), " "), strings.TrimSpace(text)
	switch {
	case utf8.RuneCountInString(text) > learner.OwnTextMaxRunes:
		return learner.OwnText{}, tooLong(r)
	case utf8.RuneCountInString(title) > learner.OwnTextTitleMaxRunes:
		return learner.OwnText{}, webpart.LocaleText(r, "The title is too long. Use up to 80 characters.", "標題太長了，最多 80 個字。")
	}
	if problem := o.Problem(r, text); problem != "" {
		return learner.OwnText{}, problem
	}
	sentences := o.Split(text)
	if i := slices.IndexFunc(sentences, func(s string) bool { return utf8.RuneCountInString(s) > learner.OwnTextLineMaxRunes }); i >= 0 {
		return learner.OwnText{}, fmt.Sprintf(webpart.LocaleText(r, "Sentence %d is longer than 400 characters. Break it into lines.", "第 %d 句超過 400 個字，請在中間換行。"), i+1)
	}
	if title == "" {
		title = TitleFrom(sentences[0], o.TitleLength)
	}
	return learner.OwnText{Title: title, Sentences: sentences, Created: time.Now()}, ""
}

func tooLong(r *http.Request) string {
	return webpart.LocaleText(r, "This text is too long. Keep it to 20,000 characters.", "文章太長了，最多 20,000 個字。")
}

// TitleFrom names a text after its first sentence, cut to length characters.
func TitleFrom(first string, length int) string {
	if runes := []rune(first); len(runes) > length {
		return string(runes[:length]) + "…"
	}
	return first
}

// Save keeps a text and answers with its article.
func (o OwnTexts) Save(w http.ResponseWriter, r *http.Request, userID int64, text learner.OwnText) {
	if o.KnownPct != nil {
		text.KnownPct = o.KnownPct(r.Context(), userID, o.Article(text))
	}
	id, saved, err := o.Store.SaveOwnText(r.Context(), userID, text)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to save an own text", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !saved {
		o.RenderFull(w, r)
		return
	}
	text.ID = id
	o.renderSaved(w, r, o.Article(text).ID)
}

// RenderFull says that the learner keeps as many texts as they can.
func (o OwnTexts) RenderFull(w http.ResponseWriter, r *http.Request) {
	webpart.RenderUserError(w, r, http.StatusConflict, fmt.Sprintf(webpart.LocaleText(r, "You already keep %d texts. Delete one you have finished first.", "你已經存了 %d 篇，請先刪掉一篇讀完的。"), learner.OwnTextLimit))
}

func (o OwnTexts) delete(w http.ResponseWriter, r *http.Request, userID int64) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.PostFormValue("id"), ownArticlePrefix), 10, 64)
	if err != nil || !o.Keeps(userID) {
		webpart.RenderError(w, r, http.StatusBadRequest, "bad id")
		return
	}
	if _, err := o.Store.DeleteOwnText(r.Context(), userID, id); err != nil {
		slog.ErrorContext(r.Context(), "failed to delete an own text", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	o.renderSaved(w, r, "")
}

func (o OwnTexts) renderSaved(w http.ResponseWriter, r *http.Request, id string) {
	if err := o.Host.Render(w, r, "own_text", SavedText{ID: id}); err != nil {
		slog.WarnContext(r.Context(), "failed to render a saved text", "error", err)
	}
}
