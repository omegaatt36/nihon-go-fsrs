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

// counterQuizView is one numbers-and-counters question: the written form and four readings.
type counterQuizView struct {
	Group   domain.CounterGroup
	Prompt  string
	Answer  string
	Options []string
	// Accepted lists every reading scored correct; the first is the taught one.
	Accepted []string
	ItemKey  string
	// Counter names the counter word ("本") or "" for plain numbers.
	Counter string
	// Meaning says what the counter counts, shown under the prompt.
	Meaning  string
	NextHref string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
}

type counterAnswerView struct {
	Group    domain.CounterGroup
	Correct  bool
	Picked   string
	Prompt   string
	Answer   string
	Accepted []string
	Counter  string
	Meaning  string
	Audio    string
	NextHref string
}

func counterGroupOf(v string) domain.CounterGroup {
	group := domain.CounterGroup(v)
	if !group.Valid() {
		return domain.CounterAllGroups
	}
	return group
}

func counterNextHref(group domain.CounterGroup) string {
	return "/ui/quiz?kind=counter&group=" + url.QueryEscape(string(group))
}

func counterQuestionView(q practice.CounterQuestion, group domain.CounterGroup, nextHref string, fromDueQueue bool) counterQuizView {
	return counterQuizView{
		Group:        group,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		Accepted:     q.Item.Readings,
		ItemKey:      q.Item.ItemKey(),
		Counter:      q.Item.Counter,
		Meaning:      q.Item.Meaning,
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
}

func (h *Handler) handleCounterQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	group := counterGroupOf(r.URL.Query().Get("group"))
	pick := h.scheduler.CounterPicker(r.Context(), userID, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		// A retry link names its item; widen to every group so it is always found.
		group = domain.CounterAllGroups
		pick = practice.Focus[domain.CounterItem](focus)
	}
	q, ok, err := practice.GenerateCounter(group, pick)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		h.renderPlanUnavailable(w, r, userID)
		return
	}
	if err := h.render(w, r, "counter_quiz", counterQuestionView(q, group, counterNextHref(group), false)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render counter quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// handleCounterAnswer scores the picked reading against every reading of the item the form names.
func (h *Handler) handleCounterAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	item, ok := domain.CounterByKey(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	group := counterGroupOf(r.PostFormValue("group"))
	picked := r.PostFormValue("picked")
	isCorrect := item.Accepts(normalizeAnswer(picked))

	if !h.recordAnswer(w, r, userID, domain.ItemCounter, domain.CounterRead, item.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	if !isCorrect {
		h.noteMistake(r, userID, domain.ItemCounter, domain.CounterRead, item.ItemKey(), item.Readings[0])
	}

	nextHref := counterNextHref(group)
	if fromDueQueue {
		nextHref = dueNextHref()
	}

	if err := h.renderAnswer(w, r, userID, "counter_result", isCorrect, counterAnswerView{
		Group:    group,
		Correct:  isCorrect,
		Picked:   picked,
		Prompt:   item.Written,
		Answer:   item.Readings[0],
		Accepted: item.Readings,
		Counter:  item.Counter,
		Meaning:  item.Meaning,
		Audio:    h.catalog.CounterAudio(item.Written),
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render counter result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

var counterDrill = drill{
	kind:    domain.ItemCounter,
	title:   "數字量詞",
	titleEN: "Numbers & Counters",
	label:   counterLabel,
	// Built from a static table, so always available.
	enabled:   func(*Handler, http.ResponseWriter, *http.Request) bool { return true },
	available: func(*Handler) bool { return true },
	coverage: func(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
		return h.poolProgress(ctx, userID, domain.ItemCounter, practice.CounterPoolKeys(domain.CounterAllGroups)), true
	},
	quiz:   (*Handler).handleCounterQuiz,
	answer: (*Handler).handleCounterAnswer,
	askable: func(*Handler, context.Context, int64) askableFunc {
		return func(d practice.DueItem) (bool, error) {
			_, ok := domain.CounterByKey(d.ItemKey)
			return ok, nil
		}
	},
	ask: (*Handler).askCounter,
	retryHref: func(key, _ string, _ bool) string {
		return counterNextHref(domain.CounterAllGroups) + "&focus=" + url.QueryEscape(key)
	},
	againHref: func(r *http.Request) string {
		return counterNextHref(counterGroupOf(r.PostFormValue("group")))
	},
}

func (h *Handler) askCounter(w http.ResponseWriter, r *http.Request, _ int64, due practice.DueItem, nextHref string, queue bool) {
	cq, ok, err := practice.GenerateCounter(domain.CounterAllGroups, practice.Focus[domain.CounterItem](due.ItemKey))
	if err != nil || !ok {
		slog.ErrorContext(r.Context(), "failed to build due quiz (counter)", "item_key", due.ItemKey, "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := h.render(w, r, "counter_quiz", counterQuestionView(cq, domain.CounterAllGroups, nextHref, queue)); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (counter)", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
