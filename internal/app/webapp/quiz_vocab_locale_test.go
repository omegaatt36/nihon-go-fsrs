package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// A fresh install's English interface shows the built-in words' English
// meanings, and the answer still scores when it was asked in the other language.
func TestVocabMeaningsFollowTheInterfaceLanguage(t *testing.T) {
	h, _ := newDefaultCatalogHandler(t)
	money, ok := h.catalog.FindWord("お金\tおかね")
	if !ok || money.SimpleEN == "" {
		t.Fatalf("built-in お金 = %+v, want an English gloss", money)
	}

	for _, locale := range []string{"en", "zh-TW"} {
		t.Run(locale, func(t *testing.T) {
			english := locale == "en"
			query := url.Values{"kind": {"vocab"}, "direction": {string(domain.WordReadingMeaning)}, "set": {"n5"}, "focus": {money.ItemKey()}}
			req := authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?"+query.Encode(), nil)
			req.Header.Set("X-Nihongo-Locale", locale)
			rec := httptest.NewRecorder()
			h.handleQuiz(rec, req)
			quiz := decodeEnvelope[japanese.VocabQuizView](t, rec).Data
			if quiz.Answer != money.Gloss(english) || !slices.Contains(quiz.Options, quiz.Answer) {
				t.Fatalf("answer %q options %v, want %q", quiz.Answer, quiz.Options, money.Gloss(english))
			}

			form := url.Values{"kind": {"vocab"}, "key": {money.ItemKey()}, "direction": {string(domain.WordReadingMeaning)}, "set": {"n5"}, "picked": {money.Gloss(!english)}}
			req = authenticatedTestRequest(http.MethodPost, "/ui/api/answer", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("X-Nihongo-Locale", locale)
			rec = httptest.NewRecorder()
			h.handleAnswer(rec, req)
			if result := decodeEnvelope[japanese.VocabAnswerView](t, rec).Data; !result.Correct {
				t.Errorf("the gloss in the other language scored wrong: %+v", result)
			}
		})
	}

	browse := url.Values{"q": {"お金"}}
	req := authenticatedTestRequest(http.MethodGet, "/ui/api/browse?"+browse.Encode(), nil)
	req.Header.Set("X-Nihongo-Locale", "en")
	rec := httptest.NewRecorder()
	pageHandler(t, h, "GET browse")(rec, req)
	view := decodeEnvelope[japanese.BrowseView](t, rec).Data
	if !slices.ContainsFunc(view.Rows, func(row japanese.BrowseRowView) bool { return row.Summary == money.SimpleEN }) {
		t.Errorf("English browse rows %+v lack %q", view.Rows, money.SimpleEN)
	}
}
