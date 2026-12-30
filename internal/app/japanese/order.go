package japanese

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type OrderQuizView struct {
	Direction    string
	Prompt       string
	Answer       string
	Options      []string
	ItemKey      string
	Lesson       int
	NextHref     string
	FromDueQueue bool
	webpart.SentencePreview
}

type OrderAnswerView struct {
	Correct    bool
	Picked     string
	Answer     string
	AnswerRuby []domain.RubySegment
	Prompt     string
	Chunks     []string
	Audio      string
	Speech     string
	NextHref   string
}

type learnerOrders struct {
	courses []course.Course
	catalog *domain.Catalog
}

func (d orderDrill) load(ctx context.Context, userID int64) (learnerOrders, error) {
	courses, err := d.Courses(ctx, userID)
	if err != nil {
		return learnerOrders{}, err
	}
	return learnerOrders{courses: courses, catalog: d.catalog}, nil
}

func (l learnerOrders) reached() []jpcourse.CourseOrder {
	var out []jpcourse.CourseOrder
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseOrders(c, c.CurrentLesson, false)...)
	}
	return out
}

func (l learnerOrders) all() []jpcourse.CourseOrder {
	var out []jpcourse.CourseOrder
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseOrders(c, c.LastLesson(), false)...)
	}
	return out
}

func (l learnerOrders) find(key string) (jpcourse.CourseOrder, bool) {
	for _, o := range l.all() {
		if o.ItemKey() == key {
			return o, true
		}
	}
	return jpcourse.CourseOrder{}, false
}

func (d orderDrill) keys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	orders, err := d.load(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load course word-order sentences: %w", err)
	}
	keys := map[string]struct{}{}
	for _, o := range orders.all() {
		keys[o.ItemKey()] = struct{}{}
	}
	return keys, nil
}

func orderNextHref(scope webpart.CourseScope) string {
	return "/ui/quiz?kind=order" + scope.Query()
}

func (d orderDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.CoursesEnabled(w, r) {
		return
	}
	orders, err := d.load(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course word-order sentences", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []jpcourse.CourseOrder
	if scoped {
		found := false
		for _, c := range orders.courses {
			if c.ID == scope.Course {
				pool, found = d.catalog.CourseOrders(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			webpart.RenderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = orders.reached()
	}

	pick := jpquiz.OrderPicker(r.Context(), d.Scheduler(), userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = drill.Focus[jpcourse.CourseOrder](focus)
		if !scoped {
			pool = orders.all()
		}
	}
	if len(pool) == 0 {
		webpart.RenderError(w, r, http.StatusNotFound, "no sentences to arrange")
		return
	}
	d.renderQuestion(w, r, userID, pool, pick, orderNextHref(scope), webpart.Asking{Teach: true})
}

func (d orderDrill) renderQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []jpcourse.CourseOrder, pick drill.PickFunc[jpcourse.CourseOrder], nextHref string, at webpart.Asking) {
	i, err := pick(pool)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q jpquiz.OrderQuestion
	if ok {
		q, ok = jpquiz.GenerateOrder(pool[i])
	}
	if !ok {
		if at.Queue {
			d.RenderDueUnavailable(w, r)
		} else {
			d.RenderPlanUnavailable(w, r, userID)
		}
		return
	}
	s := q.Sentence
	if err := d.Render(w, r, "order_quiz", OrderQuizView{
		Direction:       domain.OrderArrange,
		Prompt:          s.Meaning,
		Answer:          s.Target,
		Options:         q.Chunks,
		ItemKey:         s.ItemKey(),
		Lesson:          s.Lesson,
		NextHref:        nextHref,
		FromDueQueue:    at.Queue,
		SentencePreview: d.PreviewSentence(r.Context(), userID, s.Sentence, at),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render word-order quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d orderDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.CoursesEnabled(w, r) {
		return
	}
	orders, err := d.load(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course word-order sentences", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	o, ok := orders.find(r.PostFormValue("key"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == o.Target

	if !d.RecordAnswer(w, r, userID, domain.ItemOrder, domain.OrderArrange, o.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	nextHref := orderNextHref(webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := d.RenderAnswer(w, r, userID, "order_result", isCorrect, OrderAnswerView{
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     o.Target,
		AnswerRuby: d.SentenceRuby(r.Context(), o.Target),
		Prompt:     o.Meaning,
		Chunks:     o.Chunks,
		Audio:      d.catalog.ExampleAudio(o.Target),
		Speech:     o.Target,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render word-order result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

type orderDrill struct{ host }

func newOrderDrill(h host) webpart.Drill {
	d := orderDrill{h}
	return webpart.Drill{
		Kind:      domain.ItemOrder,
		Title:     "排語序",
		TitleEN:   "Word Order",
		Enabled:   d.CoursesEnabled,
		Available: d.HasCourses,
		Coverage:  d.progress,
		Quiz:      d.serve,
		Answer:    d.answer,
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(d.keys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			orders, err := d.load(r.Context(), userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course word-order sentences for the due queue", "error", err)
				webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			d.renderQuestion(w, r, userID, orders.all(), drill.Focus[jpcourse.CourseOrder](due.ItemKey), nextHref, webpart.Asking{Queue: queue})
		},
		RetryHref: func(key, _ string, _ bool) string {
			return orderNextHref(webpart.CourseScope{}) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return orderNextHref(scope)
		},
		Lesson:      webpart.LessonPart{Step: webpart.StepOrder, Keys: d.lessonKeys, Goal: 3, Optional: true, Questions: 1},
		OfSentences: true,
	}
}

func (d orderDrill) lessonKeys(c course.Course, lesson int) []string {
	var keys []string
	for _, o := range d.catalog.CourseOrders(c, lesson, true) {
		keys = append(keys, o.ItemKey())
	}
	return keys
}

func (d orderDrill) progress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	if !d.HasCourses() {
		return webpart.Progress{}, false
	}
	orders, err := d.load(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course word-order sentences for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := orders.reached()
	if len(reached) == 0 {
		return webpart.Progress{}, false
	}
	keys := make([]string, len(reached))
	for i, o := range reached {
		keys[i] = o.ItemKey()
	}
	return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemOrder, keys), true
}
