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

// particleQuizView is the particle quiz question. Choice-only drill,
// so Accepted is always the single-element [Answer].
type particleQuizView struct {
	Set      domain.WordSet
	Prompt   string
	Answer   string
	Options  []string
	Sentence domain.ParticleSentence
	Word     domain.Word
	Accepted []string
	NextHref string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
}

func (h *Handler) handleParticleQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if h.particleQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "particle quiz not configured")
		return
	}
	set := domain.WordSet(r.URL.Query().Get("set"))

	pick := h.scheduler.ParticlePicker(r.Context(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		pick = practice.Focus[domain.ParticleSentence](focus)
	}
	q, ok, err := h.particleQuiz.GeneratePlanned(set, pick)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		h.renderPlanUnavailable(w, r, userID)
		return
	}

	if err := h.render(w, r, "particle_quiz", particleQuizView{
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
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// The drill has one choice-only mode, so no direction, form, or input parameter.
func particleNextHref(set domain.WordSet) string {
	return "/ui/quiz?kind=particle&set=" + string(set)
}

type particleAnswerView struct {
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

// handleParticleAnswer scores the picked particle against the catalog sentence the form names.
func (h *Handler) handleParticleAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if h.particleQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "particle quiz not configured")
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	q, ok := h.particleQuiz.Answer(r.PostFormValue("key"), r.PostFormValue("prefix"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := normalizeAnswer(picked) == normalizeAnswer(q.Answer)

	if !h.recordAnswer(w, r, userID, domain.ItemParticle, domain.ParticleFill, q.Sentence.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		h.noteMistake(r, userID, domain.ItemParticle, domain.ParticleFill, q.Sentence.ItemKey(), q.Answer)
	}

	nextHref := particleNextHref(set)
	if fromDueQueue {
		nextHref = dueNextHref()
	}

	full := q.Sentence.Full()
	if err := h.renderAnswer(w, r, userID, "particle_result", isCorrect, particleAnswerView{
		Set:      set,
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   q.Answer,
		Sentence: q.Sentence,
		Word:     q.Word,
		Audio:    h.catalog.ExampleAudio(full),
		Speech:   full,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render particle result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

var particleDrill = drill{
	kind:    domain.ItemParticle,
	title:   "助詞",
	titleEN: "Particles",
	label:   wordKeyLabel,
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		if h.particleQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "particle quiz not configured")
			return false
		}
		return true
	},
	available: func(h *Handler) bool { return h.particleQuiz != nil },
	coverage: func(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
		return h.particleProgress(ctx, userID, domain.SetAllWords), true
	},
	quiz:   (*Handler).handleParticleQuiz,
	answer: (*Handler).handleParticleAnswer,
	askable: func(h *Handler, _ context.Context, _ int64) askableFunc {
		return askableIn(h.particleKeys, nil)
	},
	ask: (*Handler).askParticle,
	retryHref: func(key, _ string, _ bool) string {
		// Single choice-only mode; focus alone pins the item.
		return "/ui/quiz?kind=particle&set=all&focus=" + url.QueryEscape(key)
	},
	againHref: func(r *http.Request) string {
		set := domain.WordSet(r.PostFormValue("set"))
		if !set.Valid() {
			set = domain.SetAllWords
		}
		return particleNextHref(set)
	},
}

func (h *Handler) askParticle(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	if h.particleQuiz == nil {
		renderError(w, r, http.StatusNotImplemented, "particle quiz not configured")
		return
	}
	pq := h.particleQuiz.Generate(domain.SetAllWords, practice.Focus[domain.ParticleSentence](due.ItemKey))
	if err := h.render(w, r, "particle_quiz", particleQuizView{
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
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
