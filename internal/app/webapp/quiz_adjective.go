package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// adjectiveQuizView is the adjective-conjugation question. Choice-only drill,
// so Accepted is always the single-element [Answer].
type adjectiveQuizView struct {
	Form     domain.AdjForm
	Set      domain.WordSet
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	Accepted []string
	NextHref string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
}

func adjectiveQuestionView(q practice.AdjectiveQuestion, nextHref string, fromDueQueue bool) adjectiveQuizView {
	return adjectiveQuizView{
		Form:         q.Form,
		Set:          q.Set,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		Word:         q.Word,
		Accepted:     []string{q.Answer},
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
}

func (h *Handler) handleAdjectiveQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if h.adjectiveQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "adjective quiz not configured")
		return
	}
	// Resolve the form before picking so picker and generator read one bucket.
	form := domain.AdjForm(r.URL.Query().Get("form")).Default()
	set := domain.WordSet(r.URL.Query().Get("set"))
	if !set.Valid() {
		set = domain.SetAllWords
	}

	poolSet := set
	var keep func(domain.Word) bool
	focus := r.URL.Query().Get("focus")
	if scope, ok := h.textbookScope(r.Context(), userID); ok && focus == "" {
		// A textbook focus drills its own adjectives in the forms it has taught.
		form = practice.KeepForm(form, scope.AdjForms)
		poolSet = domain.SetAllWords
		keep = func(w domain.Word) bool { return scope.Words[w.ItemKey()] }
	}
	pick := h.scheduler.AdjectivePicker(r.Context(), userID, form, time.Now())
	if focus != "" {
		pick = practice.Focus[domain.Word](focus)
	} else if keep != nil {
		pick = practice.ScopedPick(keep, pick)
	}
	aq, ok, err := h.adjectiveQuiz.GeneratePlanned(form, poolSet, pick)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		h.renderPlanUnavailable(w, r, userID)
		return
	}
	view := adjectiveQuestionView(aq, adjectiveNextHref(aq.Form, set), false)
	view.Set = set
	if err := h.render(w, r, "adjective_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render adjective quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Choice-only drill, so no input=type parameter.
func adjectiveNextHref(form domain.AdjForm, set domain.WordSet) string {
	return "/ui/quiz?kind=adjective&form=" + string(form) + "&set=" + string(set)
}

// adjectiveFormRows lists every drilled form after an answer, with the tested one marked,
// so the whole い or な pattern is seen together. It reuses the verb result's row shape.
func adjectiveFormRows(kana string, class domain.AdjClass, tested domain.AdjForm) []verbFormRow {
	rows := make([]verbFormRow, 0, len(domain.AdjForms))
	for _, f := range domain.AdjForms {
		rows = append(rows, verbFormRow{
			Key:    string(f),
			Label:  f.Label(),
			Value:  domain.ConjugateAdjective(kana, class, f),
			Tested: f == tested,
		})
	}
	return rows
}

func adjClassKey(class domain.AdjClass) string {
	if class == domain.AdjNa {
		return "na"
	}
	return "i"
}

type adjectiveAnswerView struct {
	Form       domain.AdjForm
	Set        domain.WordSet
	Correct    bool
	Picked     string
	Answer     string
	Word       domain.Word
	Class      string
	ClassLabel string
	Forms      []verbFormRow
	NextHref   string
}

// handleAdjectiveAnswer grades against the catalog adjective the form names.
func (h *Handler) handleAdjectiveAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if h.adjectiveQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "adjective quiz not configured")
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	q, ok := h.adjectiveQuiz.Answer(r.PostFormValue("key"), domain.AdjForm(r.PostFormValue("form")))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := normalizeAnswer(picked) == normalizeAnswer(q.Answer)

	if !h.recordAnswer(w, r, userID, domain.ItemAdjective, string(q.Form), q.Word.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		h.noteMistake(r, userID, domain.ItemAdjective, string(q.Form), q.Word.ItemKey(), q.Answer)
	}

	nextHref := adjectiveNextHref(q.Form, set)
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "adjective_result", isCorrect, adjectiveAnswerView{
		Form:       q.Form,
		Set:        set,
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     q.Answer,
		Word:       q.Word,
		Class:      adjClassKey(q.Class),
		ClassLabel: q.Class.Label(),
		Forms:      adjectiveFormRows(q.Word.Kana, q.Class, q.Form),
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render adjective result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

var adjectiveDrill = drill{
	kind:       domain.ItemAdjective,
	title:      "形容詞",
	titleEN:    "Adjectives",
	label:      wordKeyLabel,
	wordDetail: true,
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		if h.adjectiveQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "adjective quiz not configured")
			return false
		}
		return true
	},
	available: func(h *Handler) bool { return h.adjectiveQuiz != nil },
	coverage: func(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
		return h.adjectiveProgress(ctx, userID, domain.SetAllWords), true
	},
	quiz:   (*Handler).handleAdjectiveQuiz,
	answer: (*Handler).handleAdjectiveAnswer,
	askable: func(h *Handler, _ context.Context, _ int64) askableFunc {
		return askableIn(h.adjectiveKeys, nil)
	},
	ask: (*Handler).askAdjective,
	retryHref: func(key, direction string, _ bool) string {
		return "/ui/quiz?kind=adjective&form=" + url.QueryEscape(string(domain.AdjForm(direction).Default())) + "&set=all&focus=" + url.QueryEscape(key)
	},
	againHref: func(r *http.Request) string {
		form := domain.AdjForm(r.PostFormValue("form")).Default()
		set := domain.WordSet(r.PostFormValue("set"))
		return adjectiveNextHref(form, set)
	},
}

func (h *Handler) askAdjective(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if h.adjectiveQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "adjective quiz not configured")
		return
	}
	form := domain.AdjForm(due.Direction).Default()
	aq := h.adjectiveQuiz.Generate(form, domain.SetAllWords, practice.Focus[domain.Word](due.ItemKey))
	if err := h.render(w, r, "adjective_quiz", adjectiveQuestionView(aq, nextHref, queue)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (adjective)", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
