package passage

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

// OwnPage is the reading page of a language with no texts of its own to offer: only those the
// learner saved, the words in them and the AI tutor.
type OwnPage struct {
	Host  webpart.Host
	Texts OwnTexts
	// Study may be left out, and then words are only looked up.
	Study *StudyWords
	// Words finds the words of a sentence, in order.
	Words func(ctx context.Context, userID int64, sentence string) ([]Word, error)
}

// Page is what the web app serves.
func (p OwnPage) Page() webpart.Page {
	requests := append([]webpart.Request{
		{Method: http.MethodPost, Path: "reading/ask", Serve: Tutor{Host: p.Host, Feed: p.feed}.Ask},
		{Method: http.MethodGet, Path: "reading/words", Serve: p.sentenceWords},
	}, p.Texts.Requests()...)
	if p.Study != nil {
		requests = append(requests, p.Study.Requests()...)
	}
	return webpart.Page{Name: "reading", Get: p.serve, Requests: requests}
}

func (p OwnPage) feed(ctx context.Context, userID int64, _ string) (Feed, error) {
	if !p.Texts.Keeps(userID) {
		return Feed{Source: OwnSource}, nil
	}
	return p.Texts.Feed(ctx, userID)
}

func (p OwnPage) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !p.Texts.Keeps(userID) {
		p.Texts.RenderGuest(w, r)
		return
	}
	feed, err := p.feed(r.Context(), userID, OwnSourceID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load own texts", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	view := View{Sources: []Source{OwnSource}, Feed: feed.Listed(), AIAllowed: p.Host.AIAvailable(r.Context(), userID, ai.Reading)}
	if id := r.URL.Query().Get("id"); id != "" {
		i := slices.IndexFunc(feed.Articles, func(a Article) bool { return a.ID == id })
		if i < 0 {
			RenderGone(w, r)
			return
		}
		view.Article = &feed.Articles[i]
	}
	if p.Study != nil {
		view.Study = p.Study.list(r.Context(), userID, view.Article != nil)
	}
	if err := p.Host.Render(w, r, "reading", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reading", "error", err)
	}
}

// RenderGone says that an article is no longer listed.
func RenderGone(w http.ResponseWriter, r *http.Request) {
	webpart.RenderUserError(w, r, http.StatusNotFound, webpart.LocaleText(r, "This article is no longer in the current source list. Please return to the list and pick another article.", "這篇文章已不在目前的來源清單，請回文章列表選擇其他文章。"))
}

func (p OwnPage) sentenceWords(w http.ResponseWriter, r *http.Request, userID int64) {
	text, ok := LookupText(w, r)
	if !ok {
		return
	}
	words, err := p.Words(r.Context(), userID, text)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to look up a sentence", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := p.Host.Render(w, r, "reading_words", Words{Words: append([]Word{}, words...)}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reading words", "error", err)
	}
}

// LookupText is the sentence whose words are asked for. When it returns false it has already
// answered the request.
func LookupText(w http.ResponseWriter, r *http.Request) (string, bool) {
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	if text == "" || utf8.RuneCountInString(text) > learner.OwnTextLineMaxRunes {
		webpart.RenderUserError(w, r, http.StatusBadRequest, webpart.LocaleText(r, "Select a sentence of up to 400 characters.", "請選一句 400 字以內的句子。"))
		return "", false
	}
	return text, true
}
