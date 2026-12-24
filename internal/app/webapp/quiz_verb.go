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

// verbQuizView is the verb-conjugation quiz question. Choice-only drill,
// so Accepted is always the single-element [Answer].
type verbQuizView struct {
	Form     domain.VerbForm
	Set      domain.WordSet
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	Class    domain.VerbClass
	Accepted []string
	NextHref string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
}

func (d verbDrill) serve(h *Handler, w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.enabled(h, w, r) {
		return
	}
	// Mirror VerbQuiz.Generate's internal resolution so picker and generator read one bucket.
	form := domain.VerbForm(r.URL.Query().Get("form")).Default()
	set := domain.WordSet(r.URL.Query().Get("set"))
	if !set.Valid() {
		set = domain.SetAllWords
	}

	poolSet := set
	var keep func(domain.Word) bool
	focus := r.URL.Query().Get("focus")
	if scope, ok := h.textbookScope(r.Context(), userID); ok && focus == "" {
		// A textbook focus drills its own verbs in the forms it has taught.
		form = practice.KeepForm(form, scope.VerbForms)
		poolSet = domain.SetAllWords
		keep = func(w domain.Word) bool { return scope.Words[w.ItemKey()] }
	}
	pick := h.scheduler.VerbPicker(r.Context(), userID, form, time.Now())
	if focus != "" {
		pick = practice.Focus[domain.Word](focus)
	} else if keep != nil {
		pick = practice.ScopedPick(keep, pick)
	}
	vq, ok, err := d.quiz.GeneratePlanned(form, poolSet, pick)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		h.renderPlanUnavailable(w, r, userID)
		return
	}

	if err := h.render(w, r, "verb_quiz", verbQuizView{
		Form:     vq.Form,
		Set:      set,
		Prompt:   vq.Prompt,
		Answer:   vq.Answer,
		Options:  vq.Options,
		Word:     vq.Word,
		Class:    vq.Class,
		Accepted: []string{vq.Answer},
		NextHref: verbNextHref(vq.Form, set),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render verb quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Choice-only drill, so no input=type parameter.
func verbNextHref(form domain.VerbForm, set domain.WordSet) string {
	return "/ui/quiz?kind=verb&form=" + string(form) + "&set=" + string(set)
}

// Shown as a full paradigm after answering, so the forms reinforce the verb class together.
type verbFormRow struct {
	Key    string
	Label  string
	Value  string
	Tested bool
}

// Marks the tested form so the result can highlight it.
func verbFormRows(kanji, kana string, class domain.VerbClass, tested domain.VerbForm) []verbFormRow {
	rows := make([]verbFormRow, 0, len(domain.VerbForms))
	for _, f := range domain.VerbForms {
		if !domain.HasForm(kanji, kana, f) {
			continue
		}
		rows = append(rows, verbFormRow{
			Key:    string(f),
			Label:  f.Label(),
			Value:  domain.Conjugate(kanji, kana, class, f),
			Tested: f == tested,
		})
	}
	return rows
}

type verbAnswerView struct {
	Form     domain.VerbForm
	Set      domain.WordSet
	Correct  bool
	Picked   string
	Answer   string
	Word     domain.Word
	Class    domain.VerbClass
	Forms    []verbFormRow
	NextHref string
}

// answer conjugates the catalog verb the form names; exactly one form is correct.
func (d verbDrill) answer(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.enabled(h, w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	q, ok := d.quiz.Answer(r.PostFormValue("key"), domain.VerbForm(r.PostFormValue("form")))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := normalizeAnswer(picked) == normalizeAnswer(q.Answer)

	if !h.recordAnswer(w, r, userID, domain.ItemVerb, string(q.Form), q.Word.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		h.noteMistake(r, userID, domain.ItemVerb, string(q.Form), q.Word.ItemKey(), q.Answer)
	}

	nextHref := verbNextHref(q.Form, set)
	if fromDueQueue {
		nextHref = dueNextHref()
	}

	if err := h.renderAnswer(w, r, userID, "verb_result", isCorrect, verbAnswerView{
		Form:     q.Form,
		Set:      set,
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   q.Answer,
		Word:     q.Word,
		Class:    q.Class,
		Forms:    verbFormRows(q.Word.Kanji, q.Word.Kana, q.Class, q.Form),
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render verb result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// verbDrill is the verb drill over the loaded catalog.
type verbDrill struct {
	quizContent[practice.VerbQuiz]
}

func newVerbDrill(quiz *practice.VerbQuiz) drill {
	d := verbDrill{newQuizContent("verb", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return drill{
		kind:       domain.ItemVerb,
		title:      "動詞",
		titleEN:    "Verbs",
		label:      wordKeyLabel,
		wordDetail: true,
		enabled:    d.enabled,
		available:  d.available,
		coverage: func(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
			return h.poolProgress(ctx, userID, domain.ItemVerb, d.keys), true
		},
		quiz:    d.serve,
		answer:  d.answer,
		askable: func(*Handler, context.Context, int64) askableFunc { return askableIn(d.known, nil) },
		ask:     d.ask,
		retryHref: func(key, direction string, _ bool) string {
			return "/ui/quiz?kind=verb&form=" + url.QueryEscape(string(domain.VerbForm(direction).Default())) + "&set=all&focus=" + url.QueryEscape(key)
		},
		againHref: func(r *http.Request) string {
			form := domain.VerbForm(r.PostFormValue("form")).Default()
			set := domain.WordSet(r.PostFormValue("set"))
			return verbNextHref(form, set)
		},
	}
}

func (d verbDrill) ask(h *Handler, w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.enabled(h, w, r) {
		return
	}
	form := domain.VerbForm(due.Direction).Default()
	vq := d.quiz.Generate(form, domain.SetAllWords, practice.Focus[domain.Word](due.ItemKey))
	if err := h.render(w, r, "verb_quiz", verbQuizView{
		Form:         vq.Form,
		Set:          vq.Set,
		Prompt:       vq.Prompt,
		Answer:       vq.Answer,
		Options:      vq.Options,
		Word:         vq.Word,
		Class:        vq.Class,
		Accepted:     []string{vq.Answer},
		NextHref:     nextHref,
		FromDueQueue: queue,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (verb)", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
