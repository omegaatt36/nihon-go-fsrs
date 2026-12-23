package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// orderQuizView gives a textbook sentence's chunks shuffled under its
// translation; the learner taps them back into order.
type orderQuizView struct {
	Direction string
	// Prompt is the translation; Answer is the whole sentence the chunks rejoin to.
	Prompt string
	Answer string
	// Options holds the shuffled chunks.
	Options  []string
	ItemKey  string
	Lesson   int
	NextHref string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	sentencePreview
}

type orderAnswerView struct {
	Correct bool
	Picked  string
	Answer  string
	// AnswerRuby is Answer with dictionary readings over its kanji words.
	AnswerRuby []domain.RubySegment
	Prompt     string
	// Chunks is the sentence cut in its own order, shown after every answer.
	Chunks []string
	// Audio is the recorded clip when present; Speech is the fallback text to synthesize.
	Audio    string
	Speech   string
	NextHref string
}

// ordersReached returns the word-order sentences of every course up to the lesson it has reached.
func (l learnerSentences) ordersReached() []domain.CourseOrder {
	var out []domain.CourseOrder
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseOrders(c, c.CurrentLesson, false)...)
	}
	return out
}

// ordersAll returns every word-order sentence of every course, reached or not.
func (l learnerSentences) ordersAll() []domain.CourseOrder {
	var out []domain.CourseOrder
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseOrders(c, maxLesson(c), false)...)
	}
	return out
}

// orderFind returns the first course's word-order sentence with the given key.
func (l learnerSentences) orderFind(key string) (domain.CourseOrder, bool) {
	for _, o := range l.ordersAll() {
		if o.ItemKey() == key {
			return o, true
		}
	}
	return domain.CourseOrder{}, false
}

// orderKeys returns the progress keys of every word-order sentence a learner can be asked.
func (h *Handler) orderKeys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load course word-order sentences: %w", err)
	}
	keys := map[string]struct{}{}
	for _, o := range sentences.ordersAll() {
		keys[o.ItemKey()] = struct{}{}
	}
	return keys, nil
}

func orderNextHref(scope courseScope, scoped bool) string {
	return "/ui/quiz?kind=order" + scopeQuery(scope, scoped)
}

// handleOrderQuiz serves a word-order question from one course's lessons when
// the URL names a course, otherwise from every course up to its current lesson.
func (h *Handler) handleOrderQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if !h.coursesEnabled(w, r) {
		return
	}
	sentences, err := h.loadLearnerSentences(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course word-order sentences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := parseCourseScope(query)
	var pool []domain.CourseOrder
	if scoped {
		found := false
		for _, c := range sentences.courses {
			if c.ID == scope.Course {
				pool, found = h.catalog.CourseOrders(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = sentences.ordersReached()
	}

	pick := h.scheduler.OrderPicker(r.Context(), userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = practice.Focus[domain.CourseOrder](focus)
		if !scoped {
			pool = sentences.ordersAll()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no sentences to arrange")
		return
	}
	h.renderOrderQuestion(w, r, userID, pool, pick, orderNextHref(scope, scoped), false)
}

func (h *Handler) renderOrderQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []domain.CourseOrder, pick practice.PickFunc[domain.CourseOrder], nextHref string, fromDueQueue bool) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q practice.OrderQuestion
	if ok {
		q, ok = practice.GenerateOrder(pool[i])
	}
	if !ok {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	s := q.Sentence
	if err := h.render(w, r, "order_quiz", orderQuizView{
		Direction:       domain.OrderArrange,
		Prompt:          s.Meaning,
		Answer:          s.Target,
		Options:         q.Chunks,
		ItemKey:         s.ItemKey(),
		Lesson:          s.Lesson,
		NextHref:        nextHref,
		FromDueQueue:    fromDueQueue,
		sentencePreview: h.previewSentence(r.Context(), userID, s.CourseSentence, fromDueQueue),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render word-order quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// handleOrderAnswer scores the arranged chunks, sent joined, against the sentence.
func (h *Handler) handleOrderAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !h.coursesEnabled(w, r) {
		return
	}
	sentences, err := h.loadLearnerSentences(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course word-order sentences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	o, ok := sentences.orderFind(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == o.Target

	if !h.recordAnswer(w, r, userID, domain.ItemOrder, domain.OrderArrange, o.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
	nextHref := orderNextHref(courseScope{}, false)
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "order_result", isCorrect, orderAnswerView{
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     o.Target,
		AnswerRuby: h.sentenceRuby(r.Context(), o.Target),
		Prompt:     o.Meaning,
		Chunks:     o.Chunks,
		Audio:      h.catalog.ExampleAudio(o.Target),
		Speech:     o.Target,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render word-order result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

var orderDrill = drill{
	kind:    domain.ItemOrder,
	title:   "排語序",
	titleEN: "Word Order",
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		return h.coursesEnabled(w, r)
	},
	available: func(h *Handler) bool { return h.courses != nil },
	coverage:  (*Handler).orderProgress,
	quiz:      (*Handler).handleOrderQuiz,
	answer:    (*Handler).handleOrderAnswer,
	askable: func(h *Handler, ctx context.Context, userID int64) askableFunc {
		return askableIn(h.orderKeys(ctx, userID))
	},
	ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
		sentences, err := h.loadLearnerSentences(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course word-order sentences for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderOrderQuestion(w, r, userID, sentences.ordersAll(), practice.Focus[domain.CourseOrder](due.ItemKey), nextHref, queue)
	},
	retryHref: func(key, _ string, _ bool) string {
		return orderNextHref(courseScope{}, false) + "&focus=" + url.QueryEscape(key)
	},
	againHref: func(r *http.Request) string {
		scope, scoped := parseCourseScope(r.PostForm)
		return orderNextHref(scope, scoped)
	},
}
