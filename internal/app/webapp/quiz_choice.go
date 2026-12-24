package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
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
	// PromptAudio marks a listening question: Speech is read aloud and Prompt
	// waits for the result.
	PromptAudio bool
	Speech      string
	// Typable — see lessonWordQuizView.Typable.
	Typable bool
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	// First and Reading — see lessonWordQuizView.First.
	First   bool
	Reading string
}

type choiceAnswerView struct {
	Kind      study.ItemKind
	Direction string
	Correct   bool
	Picked    string
	Answer    string
	Reading   string
	Prompt    string
	Speech    string
	NextHref  string
}

// choiceQuiz serves one practice.ChoiceDrill.
type choiceQuiz struct {
	practice.ChoiceDrill
	h     *Handler
	items map[string]practice.ChoiceItem
	keys  []string
}

// choiceDrill makes the drill d describes one the pages, the review queue and
// the retry links can use like the built-in ones.
func (h *Handler) choiceDrill(d practice.ChoiceDrill) webpart.Drill {
	q := choiceQuiz{ChoiceDrill: d, h: h, items: make(map[string]practice.ChoiceItem, len(d.Items))}
	for _, item := range d.Items {
		q.items[item.Key] = item
		q.keys = append(q.keys, item.Key)
	}
	known := webpart.KeySet(q.keys)
	return webpart.Drill{
		Kind:      d.Kind,
		Title:     d.Title,
		TitleEN:   d.TitleEN,
		Enabled:   func(http.ResponseWriter, *http.Request) bool { return true },
		Available: func() bool { return true },
		Coverage:  q.coverage,
		Quiz:      q.quiz,
		Answer:    q.answer,
		Askable: func(context.Context, int64) webpart.AskableFunc {
			return func(due practice.DueItem) (bool, error) {
				_, ok := known[due.ItemKey]
				return ok && (due.Direction != practice.ChoiceListening || q.Listens()), nil
			}
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			q.render(w, r, userID, q.focus(due.ItemKey, due.Direction), nextHref, queue)
		},
		RetryHref: func(key, direction string, _ bool) string {
			href := q.href("") + "&focus=" + url.QueryEscape(key)
			if direction == practice.ChoiceListening {
				href += "&direction=" + direction
			}
			return href
		},
		AgainHref: func(r *http.Request) string { return q.href(r.PostFormValue("direction")) },
		Label:     q.label,
	}
}

// href starts a round in the direction a quiz URL gave.
func (q choiceQuiz) href(direction string) string {
	return "/ui/quiz?kind=" + url.QueryEscape(string(q.Kind)) + mixedQuery(direction)
}

// focus asks for one item in the direction of its card.
func (q choiceQuiz) focus(key, direction string) []drillAsk[practice.ChoiceItem] {
	if direction != practice.ChoiceListening || !q.Listens() {
		direction = practice.ChoicePick
	}
	return []drillAsk[practice.ChoiceItem]{{direction, practice.Focus[practice.ChoiceItem](key)}}
}

func (q choiceQuiz) label(key string) string {
	if item, ok := q.items[key]; ok {
		return item.Prompt + "：" + item.Answer
	}
	return key
}

func (q choiceQuiz) coverage(ctx context.Context, userID int64) (webpart.Progress, bool) {
	return webpart.PoolProgress(ctx, q.h.scheduler, userID, q.Kind, q.keys), true
}

func (q choiceQuiz) quiz(w http.ResponseWriter, r *http.Request, userID int64) {
	query, now := r.URL.Query(), time.Now()
	direction := query.Get("direction")
	if focus := query.Get("focus"); focus != "" {
		q.render(w, r, userID, q.focus(focus, direction), q.href(direction), false)
		return
	}
	if !q.Listens() {
		direction = ""
	}
	asks := roundAsks(direction,
		drillAsk[practice.ChoiceItem]{practice.ChoicePick, q.h.scheduler.ChoicePicker(r.Context(), userID, q.Kind, now)},
		drillAsk[practice.ChoiceItem]{practice.ChoiceListening, q.h.scheduler.ChoiceListeningPicker(r.Context(), userID, q.Kind, now)})
	q.render(w, r, userID, asks, q.href(direction), false)
}

func (q choiceQuiz) render(w http.ResponseWriter, r *http.Request, userID int64, asks []drillAsk[practice.ChoiceItem], nextHref string, fromDueQueue bool) {
	item, direction, ok, err := nextQuestion(q.Items, asks, func(item practice.ChoiceItem, _ string) (practice.ChoiceItem, bool) { return item, true })
	if err != nil {
		q.h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		if fromDueQueue {
			q.h.renderDueUnavailable(w, r)
		} else {
			q.h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	view := choiceQuizView{
		Kind:         q.Kind,
		Direction:    direction,
		ItemKey:      item.Key,
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
	if direction == practice.ChoiceListening {
		view.Prompt, view.Answer, view.Options = item.Answer, item.Prompt, q.ListeningOptions(item)
		view.PromptAudio, view.Speech = true, item.Answer
	} else {
		view.Prompt, view.Answer, view.Options = item.Prompt, item.Answer, practice.ChoiceOptions(item)
		view.Typable = q.Typed
		if !fromDueQueue && q.h.scheduler.NeverAnswered(r.Context(), userID, q.Kind, item.Key) {
			view.First, view.Reading = true, item.Reading
		}
	}
	if err := q.h.render(w, r, "choice_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render choice quiz", "error", err, "kind", q.Kind)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (q choiceQuiz) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	item, ok := q.items[r.PostFormValue("key")]
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	direction, prompt, answer, input := practice.ChoicePick, item.Prompt, item.Answer, webpart.InputChoice
	if q.Listens() && r.PostFormValue("direction") == practice.ChoiceListening {
		direction, prompt, answer = practice.ChoiceListening, item.Answer, item.Prompt
	} else if q.Typed {
		input = webpart.InputMode(r.PostFormValue("input"))
	}
	isCorrect := picked == answer || input == webpart.InputType && matchesTyped(picked, answer)
	if !q.h.recordAnswer(w, r, userID, q.Kind, direction, item.Key, isCorrect, input.History()) {
		return
	}
	nextHref := q.href("")
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := q.h.renderAnswer(w, r, userID, "choice_result", isCorrect, choiceAnswerView{
		Kind:      q.Kind,
		Direction: direction,
		Correct:   isCorrect,
		Picked:    picked,
		Answer:    answer,
		Reading:   item.Reading,
		Prompt:    prompt,
		Speech:    item.Answer,
		NextHref:  nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render choice result", "error", err, "kind", q.Kind)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
