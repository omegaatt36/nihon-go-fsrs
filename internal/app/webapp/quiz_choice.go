package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// choiceQuizView asks a question of a drill the app brought. Every such drill
// shares this view, so Kind says which one it is.
type choiceQuizView struct {
	Kind      study.ItemKind
	Direction string
	Prompt    string
	Answer    string
	Options   []string
	ItemKey   string
	NextHref  string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	// First and Reading — see lessonWordQuizView.First.
	First   bool
	Reading string
}

type choiceAnswerView struct {
	Kind     study.ItemKind
	Correct  bool
	Picked   string
	Answer   string
	Reading  string
	Prompt   string
	Speech   string
	NextHref string
}

// choiceQuiz serves one practice.ChoiceDrill.
type choiceQuiz struct {
	practice.ChoiceDrill
	items map[string]practice.ChoiceItem
	keys  []string
}

// choiceDrill makes the drill d describes one the pages, the review queue and
// the retry links can use like the built-in ones.
func choiceDrill(d practice.ChoiceDrill) drill {
	q := choiceQuiz{ChoiceDrill: d, items: make(map[string]practice.ChoiceItem, len(d.Items))}
	for _, item := range d.Items {
		q.items[item.Key] = item
		q.keys = append(q.keys, item.Key)
	}
	known := keySet(q.keys)
	return drill{
		kind:      d.Kind,
		title:     d.Title,
		titleEN:   d.TitleEN,
		enabled:   func(*Handler, http.ResponseWriter, *http.Request) bool { return true },
		available: func(*Handler) bool { return true },
		coverage:  q.coverage,
		quiz:      q.quiz,
		answer:    q.answer,
		askable:   func(*Handler, context.Context, int64) askableFunc { return askableIn(known, nil) },
		ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			q.render(h, w, r, userID, practice.Focus[practice.ChoiceItem](due.ItemKey), nextHref, queue)
		},
		retryHref: func(key, _ string, _ bool) string { return q.href() + "&focus=" + url.QueryEscape(key) },
		againHref: func(*http.Request) string { return q.href() },
		label:     q.label,
	}
}

func (q choiceQuiz) href() string {
	return "/ui/quiz?kind=" + url.QueryEscape(string(q.Kind))
}

func (q choiceQuiz) label(_ *Handler, key string) string {
	if item, ok := q.items[key]; ok {
		return item.Prompt + "：" + item.Answer
	}
	return key
}

func (q choiceQuiz) coverage(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
	if h.scheduler == nil {
		return progressView{}, true
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, q.Kind, q.keys)), true
}

func (q choiceQuiz) quiz(h *Handler, w http.ResponseWriter, r *http.Request, userID int64) {
	pick := h.scheduler.ChoicePicker(r.Context(), userID, q.Kind, time.Now())
	if focus := r.URL.Query().Get("focus"); focus != "" {
		pick = practice.Focus[practice.ChoiceItem](focus)
	}
	q.render(h, w, r, userID, pick, q.href(), false)
}

func (q choiceQuiz) render(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, pick practice.PickFunc[practice.ChoiceItem], nextHref string, fromDueQueue bool) {
	i, err := pick(q.Items)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if i < 0 || i >= len(q.Items) {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	item := q.Items[i]
	view := choiceQuizView{
		Kind:         q.Kind,
		Direction:    practice.ChoicePick,
		Prompt:       item.Prompt,
		Answer:       item.Answer,
		Options:      practice.ChoiceOptions(item),
		ItemKey:      item.Key,
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
	if !fromDueQueue && h.neverAnswered(r.Context(), userID, q.Kind, item.Key) {
		view.First, view.Reading = true, item.Reading
	}
	if err := h.render(w, r, "choice_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render choice quiz", "error", err, "kind", q.Kind)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (q choiceQuiz) answer(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	item, ok := q.items[r.PostFormValue("key")]
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == item.Answer
	if !h.recordAnswer(w, r, userID, q.Kind, practice.ChoicePick, item.Key, isCorrect, study.InputChoice) {
		return
	}
	nextHref := q.href()
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "choice_result", isCorrect, choiceAnswerView{
		Kind:     q.Kind,
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   item.Answer,
		Reading:  item.Reading,
		Prompt:   item.Prompt,
		Speech:   item.Answer,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render choice result", "error", err, "kind", q.Kind)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
