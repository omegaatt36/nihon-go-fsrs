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

// AdjectiveQuizView is the adjective-conjugation question. Choice-only drill,
// so Accepted is always the single-element [Answer].
type AdjectiveQuizView struct {
	Form     domain.AdjForm
	Set      domain.WordSet
	Prompt   string
	Answer   string
	Options  []string
	Word     domain.Word
	Accepted []string
	NextHref string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
}

func adjectiveQuestionView(q practice.AdjectiveQuestion, nextHref string, fromDueQueue bool) AdjectiveQuizView {
	return AdjectiveQuizView{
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

func (d adjectiveDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.Enabled(w, r) {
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
	if scope, ok := d.TextbookScope(r.Context(), userID); ok && focus == "" {
		if scope.AdjFormsPending {
			renderConjugationUnavailable(d.Host, w, r)
			return
		}
		form = practice.KeepForm(form, scope.AdjForms)
		poolSet = domain.SetAllWords
		keep = func(w domain.Word) bool { return scope.Words[w.ItemKey()] }
	}
	pick := d.Scheduler().AdjectivePicker(r.Context(), userID, form, time.Now())
	if focus != "" {
		pick = practice.Focus[domain.Word](focus)
	} else if keep != nil {
		pick = practice.ScopedPick(keep, pick)
	}
	aq, ok, err := d.Quiz.GeneratePlanned(form, poolSet, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}
	view := adjectiveQuestionView(aq, adjectiveNextHref(aq.Form, set), false)
	view.Set = set
	if err := d.Render(w, r, "adjective_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render adjective quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Choice-only drill, so no input=type parameter.
func adjectiveNextHref(form domain.AdjForm, set domain.WordSet) string {
	return "/ui/quiz?kind=adjective&form=" + string(form) + "&set=" + string(set)
}

// adjectiveFormRows lists every drilled form after an answer, with the tested one marked,
// so the whole い or な pattern is seen together. It reuses the verb result's row shape.
func adjectiveFormRows(kana string, class domain.AdjClass, tested domain.AdjForm) []FormRow {
	rows := make([]FormRow, 0, len(domain.AdjForms))
	for _, f := range domain.AdjForms {
		rows = append(rows, FormRow{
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

type AdjectiveAnswerView struct {
	Form       domain.AdjForm
	Set        domain.WordSet
	Correct    bool
	Picked     string
	Answer     string
	Word       domain.Word
	Class      string
	ClassLabel string
	Forms      []FormRow
	NextHref   string
}

// answer grades against the catalog adjective the form names.
func (d adjectiveDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	q, ok := d.Quiz.Answer(r.PostFormValue("key"), domain.AdjForm(r.PostFormValue("form")))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := webpart.SameAnswer(picked, q.Answer)

	if !d.RecordAnswer(w, r, userID, domain.ItemAdjective, string(q.Form), q.Word.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemAdjective, string(q.Form), q.Word.ItemKey(), q.Answer)
	}

	nextHref := adjectiveNextHref(q.Form, set)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := d.RenderAnswer(w, r, userID, "adjective_result", isCorrect, AdjectiveAnswerView{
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
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// adjectiveDrill is the adjective drill over the loaded catalog.
type adjectiveDrill struct {
	webpart.Host
	webpart.QuizContent[practice.AdjectiveQuiz]
}

func newAdjectiveDrill(h webpart.Host, quiz *practice.AdjectiveQuiz) webpart.Drill {
	d := adjectiveDrill{h, webpart.NewQuizContent("adjective", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return webpart.Drill{
		Kind:       domain.ItemAdjective,
		Title:      "形容詞",
		TitleEN:    "Adjectives",
		Label:      wordKeyLabel,
		DetailHref: wordDetail(h),
		Enabled:    d.Enabled,
		Available:  d.Available,
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemAdjective, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return webpart.AskableIn(d.Known, nil) },
		Ask:     d.ask,
		RetryHref: func(key, direction string, _ bool) string {
			return "/ui/quiz?kind=adjective&form=" + url.QueryEscape(string(domain.AdjForm(direction).Default())) + "&set=all&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			form := domain.AdjForm(r.PostFormValue("form")).Default()
			set := domain.WordSet(r.PostFormValue("set"))
			return adjectiveNextHref(form, set)
		},
	}
}

func (d adjectiveDrill) ask(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.Enabled(w, r) {
		return
	}
	form := domain.AdjForm(due.Direction).Default()
	aq := d.Quiz.Generate(form, domain.SetAllWords, practice.Focus[domain.Word](due.ItemKey))
	if err := d.Render(w, r, "adjective_quiz", adjectiveQuestionView(aq, nextHref, queue)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (adjective)", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
