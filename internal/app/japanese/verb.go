package japanese

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// VerbQuizView is the verb-conjugation quiz question. Choice-only drill,
// so Accepted is always the single-element [Answer].
type VerbQuizView struct {
	Form     domain.VerbForm
	Set      domain.WordSet
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	Class    domain.VerbClass
	Accepted []string
	NextHref string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
}

func renderConjugationUnavailable(h webpart.Host, w http.ResponseWriter, r *http.Request) {
	if err := h.Render(w, r, "conjugation_unavailable", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render conjugation-unavailable", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d verbDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.Enabled(w, r) {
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
	if scope, ok := d.TextbookScope(r.Context(), userID); ok && focus == "" {
		if scope.VerbFormsPending {
			renderConjugationUnavailable(d.Host, w, r)
			return
		}
		form = practice.KeepForm(form, scope.VerbForms)
		poolSet = domain.SetAllWords
		keep = func(w domain.Word) bool { return scope.Words[w.ItemKey()] }
	}
	pick := d.Scheduler().VerbPicker(r.Context(), userID, form, time.Now())
	if focus != "" {
		pick = practice.Focus[domain.Word](focus)
	} else if keep != nil {
		pick = practice.ScopedPick(keep, pick)
	}
	vq, ok, err := d.Quiz.GeneratePlanned(form, poolSet, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}

	if err := d.Render(w, r, "verb_quiz", VerbQuizView{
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
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Choice-only drill, so no input=type parameter.
func verbNextHref(form domain.VerbForm, set domain.WordSet) string {
	return "/ui/quiz?kind=verb&form=" + string(form) + "&set=" + string(set)
}

// FormRow is one form of the paradigm shown after answering, so the forms reinforce the word class together.
type FormRow struct {
	Key    string
	Label  string
	Value  string
	Tested bool
}

// Marks the tested form so the result can highlight it.
func verbFormRows(kanji, kana string, class domain.VerbClass, tested domain.VerbForm) []FormRow {
	rows := make([]FormRow, 0, len(domain.VerbForms))
	for _, f := range domain.VerbForms {
		if !domain.HasForm(kanji, kana, f) {
			continue
		}
		rows = append(rows, FormRow{
			Key:    string(f),
			Label:  f.Label(),
			Value:  domain.Conjugate(kanji, kana, class, f),
			Tested: f == tested,
		})
	}
	return rows
}

type VerbAnswerView struct {
	Form     domain.VerbForm
	Set      domain.WordSet
	Correct  bool
	Picked   string
	Answer   string
	Word     domain.Word
	Forms    []FormRow
	NextHref string
}

// answer conjugates the catalog verb the form names; exactly one form is correct.
func (d verbDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	q, ok := d.Quiz.Answer(r.PostFormValue("key"), domain.VerbForm(r.PostFormValue("form")))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := webpart.SameAnswer(picked, q.Answer)

	if !d.RecordAnswer(w, r, userID, domain.ItemVerb, string(q.Form), q.Word.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemVerb, string(q.Form), q.Word.ItemKey(), q.Answer)
	}

	nextHref := verbNextHref(q.Form, set)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	if err := d.RenderAnswer(w, r, userID, "verb_result", isCorrect, VerbAnswerView{
		Form:     q.Form,
		Set:      set,
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   q.Answer,
		Word:     q.Word,
		Forms:    verbFormRows(q.Word.Kanji, q.Word.Kana, q.Class, q.Form),
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render verb result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// verbDrill is the verb drill over the loaded catalog.
type verbDrill struct {
	webpart.Host
	webpart.QuizContent[practice.VerbQuiz]
}

func newVerbDrill(h webpart.Host, quiz *practice.VerbQuiz) webpart.Drill {
	d := verbDrill{h, webpart.NewQuizContent("verb", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return webpart.Drill{
		Kind:       domain.ItemVerb,
		Title:      "動詞",
		TitleEN:    "Verbs",
		Label:      wordKeyLabel,
		DetailHref: wordDetail(h),
		Enabled:    d.Enabled,
		Available:  d.Available,
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemVerb, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return webpart.AskableIn(d.Known, nil) },
		Ask:     d.ask,
		RetryHref: func(key, direction string, _ bool) string {
			return "/ui/quiz?kind=verb&form=" + url.QueryEscape(string(domain.VerbForm(direction).Default())) + "&set=all&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			form := domain.VerbForm(r.PostFormValue("form")).Default()
			set := domain.WordSet(r.PostFormValue("set"))
			return verbNextHref(form, set)
		},
	}
}

func (d verbDrill) ask(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.Enabled(w, r) {
		return
	}
	form := domain.VerbForm(due.Direction).Default()
	vq := d.Quiz.Generate(form, domain.SetAllWords, practice.Focus[domain.Word](due.ItemKey))
	if err := d.Render(w, r, "verb_quiz", VerbQuizView{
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
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
