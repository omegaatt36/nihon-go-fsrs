package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// clozeQuizView is the cloze quiz question.
type clozeQuizView struct {
	Set      domain.WordSet
	Input    InputMode
	Prompt   string
	Answer   string
	Options  []string
	Sentence domain.ClozeSentence
	Word     domain.Word
	Accepted []string
	NextHref string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
}

func (h *Handler) handleClozeQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if h.clozeQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
		return
	}
	set := domain.WordSet(r.URL.Query().Get("set"))
	input := InputMode(r.URL.Query().Get("input"))

	pick := h.scheduler.ClozePicker(r.Context(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		pick = practice.Focus[domain.ClozeSentence](focus)
	}
	q, ok, err := h.clozeQuiz.GeneratePlanned(set, pick)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		h.renderPlanUnavailable(w, r, userID)
		return
	}

	if err := h.render(w, r, "cloze_quiz", clozeQuizView{
		Set:      q.Set,
		Input:    input,
		Prompt:   q.Prompt,
		Answer:   q.Answer,
		Options:  q.Options,
		Sentence: q.Sentence,
		Word:     q.Word,
		Accepted: q.Accepted,
		NextHref: clozeNextHref(q.Set, input),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render cloze quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func clozeNextHref(set domain.WordSet, inputs ...InputMode) string {
	href := "/ui/quiz?kind=cloze&set=" + string(set)
	if len(inputs) > 0 && inputs[0] == InputType {
		href += "&input=type"
	}
	return href
}

type clozeAnswerView struct {
	Set      domain.WordSet
	Correct  bool
	Picked   string
	Answer   string
	Sentence domain.ClozeSentence
	Word     domain.Word
	// AnswerRuby is the blanked headword split with its reading when the
	// blank was written in kanji.
	AnswerRuby []domain.RubySegment
	Audio      string
	Speech     string
	NextHref   string
}

// handleClozeAnswer scores the picked or typed answer against the catalog sentence the form names.
func (h *Handler) handleClozeAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if h.clozeQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	input := InputMode(r.PostFormValue("input"))
	q, ok := h.clozeQuiz.Answer(r.PostFormValue("key"), r.PostFormValue("prefix"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := scoreAccepted(picked, q.Accepted)

	if !h.recordAnswer(w, r, userID, domain.ItemCloze, domain.ClozeFill, q.Sentence.ItemKey(), isCorrect, historyInput(input)) {
		return
	}

	nextHref := clozeNextHref(set, input)
	if fromDueQueue {
		nextHref = dueNextHref()
	}

	full := q.Sentence.Full()
	if err := h.renderAnswer(w, r, userID, "cloze_result", isCorrect, clozeAnswerView{
		Set:        set,
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     q.Answer,
		Sentence:   q.Sentence,
		Word:       q.Word,
		AnswerRuby: headwordRuby(q.Answer, q.Word),
		Audio:      h.catalog.ExampleAudio(full),
		Speech:     full,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render cloze result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

var clozeDrill = drill{
	kind:    domain.ItemCloze,
	title:   "例句",
	titleEN: "Cloze",
	typable: func(string) bool { return true },
	label:   wordKeyLabel,
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		if h.clozeQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
			return false
		}
		return true
	},
	available: func(h *Handler) bool { return h.clozeQuiz != nil },
	coverage: func(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
		return h.clozeProgress(ctx, userID, domain.SetAllWords), true
	},
	quiz:   (*Handler).handleClozeQuiz,
	answer: (*Handler).handleClozeAnswer,
	askable: func(h *Handler, _ context.Context, _ int64) askableFunc {
		return askableIn(h.clozeKeys, nil)
	},
	ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
		if h.clozeQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
			return
		}
		cq := h.clozeQuiz.Generate(domain.SetAllWords, practice.Focus[domain.ClozeSentence](due.ItemKey))
		input := InputChoice
		if h.loadDrillInputs(r, userID).typed(domain.ItemCloze, due.Direction) {
			input = InputType
		}
		if err := h.render(w, r, "cloze_quiz", clozeQuizView{
			Set:          cq.Set,
			Input:        input,
			Prompt:       cq.Prompt,
			Answer:       cq.Answer,
			Options:      cq.Options,
			Sentence:     cq.Sentence,
			Word:         cq.Word,
			Accepted:     cq.Accepted,
			NextHref:     nextHref,
			FromDueQueue: queue,
		}); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (cloze)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}
	},
	retryHref: func(key, _ string, typed bool) string {
		href := "/ui/quiz?kind=cloze&set=all&focus=" + url.QueryEscape(key)
		if typed {
			href += "&input=type"
		}
		return href
	},
	againHref: func(r *http.Request) string {
		set := domain.WordSet(r.PostFormValue("set"))
		if !set.Valid() {
			set = domain.SetAllWords
		}
		return clozeNextHref(set, InputMode(r.PostFormValue("input")))
	},
}
