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

// ParticleQuizView is the particle quiz question. Choice-only drill,
// so Accepted is always the single-element [Answer].
type ParticleQuizView struct {
	Set      domain.WordSet
	Prompt   string
	Answer   string
	Options  []string
	Sentence domain.ParticleSentence
	Word     domain.Word
	Accepted []string
	NextHref string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
}

func (d particleDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.URL.Query().Get("set"))

	pick := d.Scheduler().ParticlePicker(r.Context(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		pick = practice.Focus[domain.ParticleSentence](focus)
	}
	q, ok, err := d.Quiz.GeneratePlanned(set, pick)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		d.RenderPlanUnavailable(w, r, userID)
		return
	}

	if err := d.Render(w, r, "particle_quiz", ParticleQuizView{
		Set:      q.Set,
		Prompt:   q.Prompt,
		Answer:   q.Answer,
		Options:  q.Options,
		Sentence: q.Sentence,
		Word:     q.Word,
		Accepted: []string{q.Answer},
		NextHref: particleNextHref(q.Set),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render particle quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// The drill has one choice-only mode, so no direction, form, or input parameter.
func particleNextHref(set domain.WordSet) string {
	return "/ui/quiz?kind=particle&set=" + string(set)
}

type ParticleAnswerView struct {
	Set      domain.WordSet
	Correct  bool
	Picked   string
	Answer   string
	Sentence domain.ParticleSentence
	Word     domain.Word
	Audio    string
	Speech   string
	NextHref string
}

// answer scores the picked particle against the catalog sentence the form names.
func (d particleDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.Enabled(w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	q, ok := d.Quiz.Answer(r.PostFormValue("key"), r.PostFormValue("prefix"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := webpart.SameAnswer(picked, q.Answer)

	if !d.RecordAnswer(w, r, userID, domain.ItemParticle, domain.ParticleFill, q.Sentence.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		d.NoteMistake(r, userID, domain.ItemParticle, domain.ParticleFill, q.Sentence.ItemKey(), q.Answer)
	}

	nextHref := particleNextHref(set)
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}

	full := q.Sentence.Full()
	if err := d.RenderAnswer(w, r, userID, "particle_result", isCorrect, ParticleAnswerView{
		Set:      set,
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   q.Answer,
		Sentence: q.Sentence,
		Word:     q.Word,
		Audio:    d.Catalog().ExampleAudio(full),
		Speech:   full,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render particle result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// particleDrill is the particle drill over the loaded catalog.
type particleDrill struct {
	webpart.Host
	webpart.QuizContent[practice.ParticleQuiz]
}

func newParticleDrill(h webpart.Host, quiz *practice.ParticleQuiz) webpart.Drill {
	d := particleDrill{h, webpart.NewQuizContent("particle", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return webpart.Drill{
		Kind:      domain.ItemParticle,
		Title:     "助詞",
		TitleEN:   "Particles",
		Label:     wordKeyLabel,
		Enabled:   d.Enabled,
		Available: d.Available,
		Coverage: func(ctx context.Context, userID int64) (webpart.Progress, bool) {
			return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemParticle, d.Keys), true
		},
		Quiz:    d.serve,
		Answer:  d.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc { return webpart.AskableIn(d.Known, nil) },
		Ask:     d.ask,
		RetryHref: func(key, _ string, _ bool) string {
			// Single choice-only mode; focus alone pins the item.
			return "/ui/quiz?kind=particle&set=all&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			set := domain.WordSet(r.PostFormValue("set"))
			if !set.Valid() {
				set = domain.SetAllWords
			}
			return particleNextHref(set)
		},
	}
}

func (d particleDrill) ask(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.Enabled(w, r) {
		return
	}
	pq := d.Quiz.Generate(domain.SetAllWords, practice.Focus[domain.ParticleSentence](due.ItemKey))
	if err := d.Render(w, r, "particle_quiz", ParticleQuizView{
		Set:          pq.Set,
		Prompt:       pq.Prompt,
		Answer:       pq.Answer,
		Options:      pq.Options,
		Sentence:     pq.Sentence,
		Word:         pq.Word,
		Accepted:     []string{pq.Answer},
		NextHref:     nextHref,
		FromDueQueue: queue,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (particle)", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
