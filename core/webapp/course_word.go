package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const courseWordPath = "/ui/word"

type courseWordView struct {
	Word            string
	Reading         string
	Meaning         string
	Lesson          int
	Correct         int
	Wrong           int
	MnemonicAllowed bool
	Mnemonic        *webpart.MnemonicView
}

type courseWordPrompt struct {
	Word    string
	Reading string
	Meaning string
}

func (h *Handler) courseMnemonics() webpart.Mnemonics {
	return webpart.Mnemonics{
		Host: languageHost{h}, Store: h.mnemonics, Kinds: []study.ItemKind{drill.KindLessonWord},
		Word: func(ctx context.Context, userID int64, key string) (any, bool) {
			words, err := h.loadLearnerWords(ctx, userID)
			if err != nil {
				slog.WarnContext(ctx, "failed to load course words", "error", err)
				return nil, false
			}
			w, found := words.find(key)
			return courseWordPrompt{w.Text, w.Reading, w.Meaning}, found
		},
	}
}

func (h *Handler) courseWordHref(key string) string {
	if h.mnemonics == nil {
		return ""
	}
	return courseWordPath + "?key=" + url.QueryEscape(key)
}

func (h *Handler) handleCourseWord(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx, key := r.Context(), r.URL.Query().Get("key")
	words, err := h.loadLearnerWords(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load course words", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	word, found := words.find(key)
	if !found {
		renderUserError(w, r, http.StatusNotFound, localeText(r, "This word is no longer in your textbooks.", "你的課本裡已經沒有這個單字。"))
		return
	}
	view := courseWordView{Word: word.Text, Reading: word.Reading, Meaning: word.Meaning, Lesson: word.Lesson}
	rows, err := h.scheduler.ItemProgress(ctx, userID, drill.KindLessonWord, key)
	if err != nil {
		slog.WarnContext(ctx, "failed to load word progress", "error", err)
	}
	for _, p := range rows {
		view.Correct += p.Correct
		view.Wrong += p.Wrong
	}
	aids := h.courseMnemonics()
	view.MnemonicAllowed = aids.Allowed(ctx, userID, key, h.scheduler.MarksFor(ctx, userID)[key])
	view.Mnemonic = aids.Saved(r, userID, key)
	if err := h.render(w, r, "course_word", view); err != nil {
		slog.ErrorContext(ctx, "failed to render course word", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
