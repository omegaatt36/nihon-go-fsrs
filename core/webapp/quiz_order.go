package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const (
	orderStep = "order"
	orderGoal = 3
)

type orderQuizView struct {
	Direction    string
	Prompt       string
	Answer       string
	Options      []string
	Joiner       string `json:",omitempty"`
	ItemKey      string
	Lesson       int
	NextHref     string
	FromDueQueue bool
	webpart.SentencePreview
}

type orderAnswerView struct {
	Correct    bool
	Picked     string
	Answer     string
	AnswerRuby []language.RubySegment
	Prompt     string
	Chunks     []string
	Audio      string
	Speech     string
	NextHref   string
}

type learnerOrders struct {
	courses []course.Course
	cut     func(c course.Course, through int, only bool) []course.CutSentence
}

func (h *Handler) loadLearnerOrders(ctx context.Context, userID int64) (learnerOrders, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerOrders{}, err
	}
	return learnerOrders{courses: courses, cut: h.textbook.Cut}, nil
}

func (l learnerOrders) reached() []course.CutSentence {
	var out []course.CutSentence
	for _, c := range l.courses {
		out = append(out, l.cut(c, c.CurrentLesson, false)...)
	}
	return out
}

func (l learnerOrders) all() []course.CutSentence {
	var out []course.CutSentence
	for _, c := range l.courses {
		out = append(out, l.cut(c, c.LastLesson(), false)...)
	}
	return out
}

func (l learnerOrders) find(key string) (course.CutSentence, bool) {
	for _, s := range l.all() {
		if s.ItemKey() == key {
			return s, true
		}
	}
	return course.CutSentence{}, false
}

func (h *Handler) orderKeys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	orders, err := h.loadLearnerOrders(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load course word-order sentences: %w", err)
	}
	keys := map[string]struct{}{}
	for _, s := range orders.all() {
		keys[s.ItemKey()] = struct{}{}
	}
	return keys, nil
}

func orderNextHref(scope webpart.CourseScope) string {
	return "/ui/quiz?kind=order" + scope.Query()
}

func (h *Handler) handleOrderQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if !h.coursesEnabled(w, r) {
		return
	}
	orders, err := h.loadLearnerOrders(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course word-order sentences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []course.CutSentence
	if scoped {
		found := false
		for _, c := range orders.courses {
			if c.ID == scope.Course {
				pool, found = orders.cut(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = orders.reached()
	}

	pick := drill.OrderPicker(r.Context(), h.scheduler, userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = drill.Focus[course.CutSentence](focus)
		if !scoped {
			pool = orders.all()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no sentences to arrange")
		return
	}
	h.renderOrderQuestion(w, r, userID, pool, pick, orderNextHref(scope), webpart.Asking{Teach: true})
}

func (h *Handler) renderOrderQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []course.CutSentence, pick drill.PickFunc[course.CutSentence], nextHref string, at webpart.Asking) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q drill.OrderQuestion
	if ok {
		q, ok = drill.GenerateOrder(pool[i])
	}
	if !ok {
		if at.Queue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	s := q.Sentence
	if err := h.render(w, r, "order_quiz", orderQuizView{
		Direction:       drill.OrderArrange,
		Prompt:          s.Meaning,
		Answer:          s.Target,
		Options:         q.Chunks,
		Joiner:          s.Joiner,
		ItemKey:         s.ItemKey(),
		Lesson:          s.Lesson,
		NextHref:        nextHref,
		FromDueQueue:    at.Queue,
		SentencePreview: h.previewSentence(r.Context(), userID, s.Sentence, at),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render word-order quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) handleOrderAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !h.coursesEnabled(w, r) {
		return
	}
	orders, err := h.loadLearnerOrders(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course word-order sentences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	s, ok := orders.find(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == s.Target

	if !h.recordAnswer(w, r, userID, drill.KindOrder, drill.OrderArrange, s.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	nextHref := orderNextHref(webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "order_result", isCorrect, orderAnswerView{
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     s.Target,
		AnswerRuby: h.sentenceRuby(r.Context(), s.Target),
		Prompt:     s.Meaning,
		Chunks:     s.Chunks,
		Audio:      h.textbook.LineAudio(s.Target),
		Speech:     s.Target,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render word-order result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) orderDrill() webpart.Drill {
	return webpart.Drill{
		Kind:      drill.KindOrder,
		Title:     "排語序",
		TitleEN:   "Word Order",
		Enabled:   h.coursesEnabled,
		Available: func() bool { return h.courses != nil },
		Coverage:  h.orderProgress,
		Quiz:      h.handleOrderQuiz,
		Answer:    h.handleOrderAnswer,
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(h.orderKeys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			orders, err := h.loadLearnerOrders(r.Context(), userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course word-order sentences for the due queue", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			h.renderOrderQuestion(w, r, userID, orders.all(), drill.Focus[course.CutSentence](due.ItemKey), nextHref, webpart.Asking{Queue: queue})
		},
		RetryHref: func(key, _ string, _ bool) string {
			return orderNextHref(webpart.CourseScope{}) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return orderNextHref(scope)
		},
		Lesson:      webpart.LessonPart{Step: orderStep, Keys: h.orderKeysOf, Goal: orderGoal, Optional: true, Questions: 1},
		OfSentences: true,
	}
}

func (h *Handler) orderKeysOf(c course.Course) func(lesson int) []string {
	return func(lesson int) []string {
		var keys []string
		for _, s := range h.textbook.Cut(c, lesson, true) {
			keys = append(keys, s.ItemKey())
		}
		return keys
	}
}

func (h *Handler) orderProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	if h.courses == nil {
		return webpart.Progress{}, false
	}
	orders, err := h.loadLearnerOrders(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course word-order sentences for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := orders.reached()
	if len(reached) == 0 {
		return webpart.Progress{}, false
	}
	keys := make([]string, len(reached))
	for i, s := range reached {
		keys[i] = s.ItemKey()
	}
	return webpart.PoolProgress(ctx, h.scheduler, userID, drill.KindOrder, keys), true
}
