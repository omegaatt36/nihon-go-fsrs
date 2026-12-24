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
		askable: func(*Handler, context.Context, int64) askableFunc {
			return func(due practice.DueItem) (bool, error) {
				_, ok := known[due.ItemKey]
				return ok && (due.Direction != practice.ChoiceListening || q.Listens()), nil
			}
		},
		ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			q.render(h, w, r, userID, q.focus(due.ItemKey, due.Direction), nextHref, queue)
		},
		retryHref: func(key, direction string, _ bool) string {
			href := q.href("") + "&focus=" + url.QueryEscape(key)
			if direction == practice.ChoiceListening {
				href += "&direction=" + direction
			}
			return href
		},
		againHref: func(r *http.Request) string { return q.href(r.PostFormValue("direction")) },
		label:     q.label,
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
	query, now := r.URL.Query(), time.Now()
	direction := query.Get("direction")
	if focus := query.Get("focus"); focus != "" {
		q.render(h, w, r, userID, q.focus(focus, direction), q.href(direction), false)
		return
	}
	if !q.Listens() {
		direction = ""
	}
	asks := roundAsks(direction,
		drillAsk[practice.ChoiceItem]{practice.ChoicePick, h.scheduler.ChoicePicker(r.Context(), userID, q.Kind, now)},
		drillAsk[practice.ChoiceItem]{practice.ChoiceListening, h.scheduler.ChoiceListeningPicker(r.Context(), userID, q.Kind, now)})
	q.render(h, w, r, userID, asks, q.href(direction), false)
}

func (q choiceQuiz) render(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, asks []drillAsk[practice.ChoiceItem], nextHref string, fromDueQueue bool) {
	item, direction, ok, err := nextQuestion(q.Items, asks, func(item practice.ChoiceItem, _ string) (practice.ChoiceItem, bool) { return item, true })
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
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
		if !fromDueQueue && h.neverAnswered(r.Context(), userID, q.Kind, item.Key) {
			view.First, view.Reading = true, item.Reading
		}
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
	direction, prompt, answer, input := practice.ChoicePick, item.Prompt, item.Answer, InputChoice
	if q.Listens() && r.PostFormValue("direction") == practice.ChoiceListening {
		direction, prompt, answer = practice.ChoiceListening, item.Answer, item.Prompt
	} else if q.Typed {
		input = InputMode(r.PostFormValue("input"))
	}
	isCorrect := picked == answer || input == InputType && matchesTyped(picked, answer)
	if !h.recordAnswer(w, r, userID, q.Kind, direction, item.Key, isCorrect, historyInput(input)) {
		return
	}
	nextHref := q.href("")
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "choice_result", isCorrect, choiceAnswerView{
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
