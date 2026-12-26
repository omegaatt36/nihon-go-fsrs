package japanese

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

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const (
	// ownTextSource is the reading source made of the learner's own texts.
	ownTextSource = "own"
	// ownArticlePrefix starts the article ID of an own text.
	ownArticlePrefix = "own-"
	// ownTitleFromText is how much of the first sentence names a text pasted
	// without a title.
	ownTitleFromText = 24
)

// ownReadingSource lists the learner's own texts; the web app names it.
var ownReadingSource = reading.Source{ID: ownTextSource, Graded: true}

// OwnTextSavedView names the article a saved text opens as; empty after a delete.
type OwnTextSavedView struct {
	ID string
}

// keepsOwnTexts reports whether the learner can keep texts of their own to
// read. Guests cannot: their data is purged and nothing would clean the texts up.
func (rd readingPages) keepsOwnTexts(userID int64) bool {
	return rd.ownTexts != nil && userID >= 0
}

func ownArticle(t domain.OwnText) reading.Article {
	a := reading.Article{
		ID: ownArticlePrefix + strconv.FormatInt(t.ID, 10), Title: t.Title, Published: t.Created, Authors: []string{},
		Translations: t.Meanings, ByAI: t.ByAI, SavedPct: t.KnownPct,
	}
	runes := 0
	for _, sentence := range t.Sentences {
		a.Sentences = append(a.Sentences, []domain.RubySegment{{Text: sentence}})
		runes += utf8.RuneCountInString(sentence)
	}
	a.Minutes = reading.Minutes(runes)
	a.Revision = articleRevision(a)
	return a
}

func (rd readingPages) ownTextFeed(ctx context.Context, userID int64) (reading.Feed, error) {
	feed := reading.Feed{Source: ownReadingSource, Articles: []reading.Article{}}
	texts, err := rd.ownTexts.OwnTexts(ctx, userID)
	if err != nil {
		return feed, fmt.Errorf("load own texts: %w", err)
	}
	for _, t := range texts {
		feed.Articles = append(feed.Articles, ownArticle(t))
	}
	return feed, nil
}

// saveOwn keeps a pasted text for the learner to read.
func (rd readingPages) saveOwn(w http.ResponseWriter, r *http.Request, userID int64) {
	if !rd.keepsOwnTexts(userID) {
		webpart.RenderUserError(w, r, http.StatusForbidden, webpart.LocaleText(r, "Guest mode cannot keep texts. Please sign in first.", "訪客模式不能保存文章，請先登入。"))
		return
	}
	// Form encoding writes up to nine bytes for a kana or kanji.
	r.Body = http.MaxBytesReader(w, r.Body, 10*(domain.OwnTextMaxRunes+domain.OwnTextTitleMaxRunes))
	text := domain.OwnText{Created: time.Now()}
	problem := ownTextTooLong(r)
	if err := r.ParseForm(); err == nil {
		text, problem = pastedText(r, r.PostFormValue("title"), r.PostFormValue("text"))
	}
	if problem != "" {
		webpart.RenderUserError(w, r, http.StatusUnprocessableEntity, problem)
		return
	}
	rd.saveOwnText(w, r, userID, text)
}

// pastedText cuts a pasted text into sentences, or says what the learner can
// change about it.
func pastedText(r *http.Request, title, text string) (domain.OwnText, string) {
	title, text = strings.Join(strings.Fields(title), " "), strings.TrimSpace(text)
	switch {
	case utf8.RuneCountInString(text) > domain.OwnTextMaxRunes:
		return domain.OwnText{}, ownTextTooLong(r)
	case utf8.RuneCountInString(title) > domain.OwnTextTitleMaxRunes:
		return domain.OwnText{}, webpart.LocaleText(r, "The title is too long. Use up to 80 characters.", "標題太長了，最多 80 個字。")
	case !domain.HasKana(text):
		return domain.OwnText{}, webpart.LocaleText(r, "Paste a text in Japanese. This one has no kana.", "請貼上日文文章，這段文字裡沒有假名。")
	}
	sentences := reading.SplitText(text)
	if i := slices.IndexFunc(sentences, func(s string) bool { return utf8.RuneCountInString(s) > domain.OwnTextLineMaxRunes }); i >= 0 {
		return domain.OwnText{}, fmt.Sprintf(webpart.LocaleText(r, "Sentence %d is longer than 400 characters. Break it into lines.", "第 %d 句超過 400 個字，請在中間換行。"), i+1)
	}
	if title == "" {
		title = titleFromText(sentences[0])
	}
	return domain.OwnText{Title: title, Sentences: sentences, Created: time.Now()}, ""
}

func ownTextTooLong(r *http.Request) string {
	return webpart.LocaleText(r, "This text is too long. Keep it to 20,000 characters.", "文章太長了，最多 20,000 個字。")
}

// titleFromText names a text without a title after its first sentence.
func titleFromText(first string) string {
	if runes := []rune(first); len(runes) > ownTitleFromText {
		return string(runes[:ownTitleFromText]) + "…"
	}
	return first
}

func (rd readingPages) saveOwnText(w http.ResponseWriter, r *http.Request, userID int64, text domain.OwnText) {
	article := ownArticle(text)
	if known, ok := rd.knownWords(r.Context(), userID, []reading.Article{article})[article.ID]; ok {
		text.KnownPct = &known.Pct
	}
	id, saved, err := rd.ownTexts.SaveOwnText(r.Context(), userID, text)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to save an own text", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !saved {
		renderOwnTextsFull(w, r)
		return
	}
	text.ID = id
	rd.renderOwnTextSaved(w, r, ownArticle(text).ID)
}

func renderOwnTextsFull(w http.ResponseWriter, r *http.Request) {
	webpart.RenderUserError(w, r, http.StatusConflict, fmt.Sprintf(webpart.LocaleText(r, "You already keep %d texts. Delete one you have finished first.", "你已經存了 %d 篇，請先刪掉一篇讀完的。"), domain.OwnTextLimit))
}

// deleteOwn removes one of the learner's texts. Progress on its words stays.
func (rd readingPages) deleteOwn(w http.ResponseWriter, r *http.Request, userID int64) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.PostFormValue("id"), ownArticlePrefix), 10, 64)
	if err != nil || !rd.keepsOwnTexts(userID) {
		webpart.RenderError(w, r, http.StatusBadRequest, "bad id")
		return
	}
	// A text that is already gone, as after a second tap, is what was asked for.
	if _, err := rd.ownTexts.DeleteOwnText(r.Context(), userID, id); err != nil {
		slog.ErrorContext(r.Context(), "failed to delete an own text", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	rd.renderOwnTextSaved(w, r, "")
}

func (rd readingPages) renderOwnTextSaved(w http.ResponseWriter, r *http.Request, id string) {
	if err := rd.Render(w, r, "own_text", OwnTextSavedView{ID: id}); err != nil {
		slog.WarnContext(r.Context(), "failed to render a saved text", "error", err)
	}
}
