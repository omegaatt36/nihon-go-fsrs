package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const grammarStep = "grammar"

type grammarExampleView struct {
	JA    string
	ZH    string
	Audio string
}

type grammarQuizView struct {
	Direction    string
	Prompt       string
	Answer       string
	Options      []string
	ItemKey      string
	Lesson       int
	Title        string
	Sentence     gapView
	NextHref     string
	FromDueQueue bool
	First        bool
	Pattern      string
	Note         string
	Example      *grammarExampleView
}

type grammarAnswerView struct {
	Correct  bool
	Picked   string
	Answer   string
	Prompt   string
	Title    string
	Pattern  string
	Note     string
	Audio    string
	Speech   string
	NextHref string
}

type learnerGrammar struct {
	webpart.Grammar
	courses []course.Course
	locale  string
}

func (h *Handler) loadLearnerGrammar(ctx context.Context, userID int64, locale string) (learnerGrammar, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerGrammar{}, err
	}
	return learnerGrammar{Grammar: h.textbook.Grammar, courses: courses, locale: locale}, nil
}

func (l learnerGrammar) reached() []course.CourseGrammar {
	var out []course.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.Points(c, c.CurrentLesson, false)...)
	}
	return append(out, l.BuiltIn(l.locale)...)
}

func (l learnerGrammar) all() []course.CourseGrammar {
	var out []course.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.Points(c, c.LastLesson(), false)...)
	}
	return append(out, l.BuiltIn(l.locale)...)
}

func (l learnerGrammar) find(key string) (course.CourseGrammar, bool) {
	for _, g := range l.all() {
		if g.ItemKey() == key {
			return g, true
		}
	}
	return course.CourseGrammar{}, false
}

func (h *Handler) grammarKeys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	grammar, err := h.loadLearnerGrammar(ctx, userID, "")
	if err != nil {
		return nil, fmt.Errorf("load course grammar: %w", err)
	}
	keys := map[string]struct{}{}
	for _, g := range grammar.all() {
		keys[g.ItemKey()] = struct{}{}
	}
	return keys, nil
}

func grammarNextHref(scope webpart.CourseScope) string {
	return "/ui/quiz?kind=grammar" + scope.Query()
}

func (h *Handler) handleGrammarQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	grammar, err := h.loadLearnerGrammar(r.Context(), userID, webpart.RequestLocale(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []course.CourseGrammar
	if scoped {
		if !h.coursesEnabled(w, r) {
			return
		}
		found := false
		for _, c := range grammar.courses {
			if c.ID == scope.Course {
				pool, found = grammar.Points(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = grammar.reached()
	}

	scheduler := h.scheduler
	if scope.Plan {
		scheduler = scheduler.From(study.BucketExtra, study.BucketDue)
	}
	pick := drill.GrammarPicker(r.Context(), scheduler, userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = drill.Focus[course.CourseGrammar](focus)
		if !scoped {
			pool = grammar.all()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no grammar to practise")
		return
	}
	h.renderGrammarQuestion(w, r, userID, pool, pick, grammarNextHref(scope), webpart.Asking{Teach: true})
}

func (h *Handler) renderGrammarQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []course.CourseGrammar, pick drill.PickFunc[course.CourseGrammar], nextHref string, at webpart.Asking) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q drill.GrammarQuestion
	if ok {
		q, ok = drill.GenerateGrammar(pool[i])
	}
	if !ok {
		if at.Queue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	e := q.Example
	view := grammarQuizView{
		Direction:    drill.GrammarFill,
		Prompt:       e.Before + "（　）" + e.After,
		Answer:       q.Answer,
		Options:      q.Options,
		ItemKey:      q.Point.Key,
		Lesson:       q.Point.Lesson,
		Title:        q.Point.Title,
		Sentence:     gapView{Prefix: e.Before, Answer: e.Blank, Suffix: e.After, Translation: e.Meaning},
		NextHref:     nextHref,
		FromDueQueue: at.Queue,
	}
	if at.Teach && h.scheduler.NeverAnswered(r.Context(), userID, drill.KindGrammar, pool[i].ItemKey()) {
		view.First, view.Pattern, view.Note = true, q.Point.Pattern, q.Point.Note
		view.Example = h.grammarExample(pool[i], e)
	}
	if err := h.render(w, r, "grammar_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) grammarExample(g course.CourseGrammar, asked course.GrammarBlank) *grammarExampleView {
	for _, e := range g.Examples {
		if e.Target != asked.Target {
			return &grammarExampleView{JA: e.Target, ZH: e.Meaning, Audio: h.textbook.Grammar.Audio(g.Point.Key, e.Target)}
		}
	}
	return nil
}

func (h *Handler) handleGrammarAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	grammar, err := h.loadLearnerGrammar(r.Context(), userID, webpart.RequestLocale(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	g, ok := grammar.find(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	prefix, suffix, picked := r.PostFormValue("prefix"), r.PostFormValue("suffix"), r.PostFormValue("picked")
	example, found, isCorrect := gradeGrammar(g.Examples, prefix, suffix, r.PostFormValue("zh"), picked)
	if !found {
		renderError(w, r, http.StatusBadRequest, "unknown sentence")
		return
	}

	if !h.recordAnswer(w, r, userID, drill.KindGrammar, drill.GrammarFill, g.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	nextHref := grammarNextHref(webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "grammar_result", isCorrect, grammarAnswerView{
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   example.Blank,
		Prompt:   example.Meaning,
		Title:    g.Point.Title,
		Pattern:  g.Point.Pattern,
		Note:     g.Point.Note,
		Audio:    grammar.Audio(g.Point.Key, example.Target),
		Speech:   example.Target,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func gradeGrammar(examples []course.GrammarBlank, prefix, suffix, zh, picked string) (course.GrammarBlank, bool, bool) {
	var asked course.GrammarBlank
	found := false
	for _, e := range examples {
		if e.Before == prefix && e.After == suffix && (zh == "" || e.Meaning == zh) && !e.Repeat {
			asked, found = e, true
			break
		}
	}
	if !found {
		return asked, false, false
	}
	if picked == asked.Blank {
		return asked, true, true
	}
	for _, e := range examples {
		if e.Repeat && e.Before == prefix && e.After == suffix && e.Meaning == asked.Meaning && e.Blank == picked {
			return e, true, true
		}
	}
	return asked, true, false
}

func (h *Handler) grammarDrill() webpart.Drill {
	builtIn := func() bool { return len(h.textbook.Grammar.BuiltIn("")) > 0 }
	return webpart.Drill{
		Kind:    drill.KindGrammar,
		Title:   "文法",
		TitleEN: "Grammar",
		Label:   h.grammarLabel,
		Enabled: func(w http.ResponseWriter, r *http.Request) bool {
			return builtIn() || h.coursesEnabled(w, r)
		},
		Available: func() bool { return h.courses != nil || builtIn() },
		Coverage:  h.grammarProgress,
		Quiz:      h.handleGrammarQuiz,
		Answer:    h.handleGrammarAnswer,
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(h.grammarKeys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			grammar, err := h.loadLearnerGrammar(r.Context(), userID, webpart.RequestLocale(r))
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course grammar for the due queue", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			h.renderGrammarQuestion(w, r, userID, grammar.all(), drill.Focus[course.CourseGrammar](due.ItemKey), nextHref, webpart.Asking{Queue: queue})
		},
		RetryHref: func(key, _ string, _ bool) string {
			return grammarNextHref(webpart.CourseScope{}) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return grammarNextHref(scope)
		},
		Lesson: webpart.LessonPart{Step: grammarStep, Keys: h.grammarKeysOf, Direction: drill.GrammarFill, Goal: drill.DailyGrammar, Questions: 1},
	}
}

func (h *Handler) grammarKeysOf(c course.Course) func(lesson int) []string {
	return func(lesson int) []string {
		var keys []string
		for _, g := range h.textbook.Grammar.Points(c, lesson, true) {
			if drill.CanAskGrammar(g) {
				keys = append(keys, g.ItemKey())
			}
		}
		return keys
	}
}

func (h *Handler) grammarProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	grammar, err := h.loadLearnerGrammar(ctx, userID, "")
	if err != nil {
		slog.WarnContext(ctx, "failed to load course grammar for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := grammar.reached()
	if len(reached) == 0 {
		return webpart.Progress{}, false
	}
	keys := make([]string, len(reached))
	for i, g := range reached {
		keys[i] = g.ItemKey()
	}
	return webpart.PoolProgress(ctx, h.scheduler, userID, drill.KindGrammar, keys), true
}

func (h *Handler) grammarLabel(key string) string {
	title, lesson, ok := h.textbook.Grammar.Title(key)
	switch {
	case !ok:
		return key
	case lesson > 0:
		return "第 " + strconv.Itoa(lesson) + " 課：" + title
	default:
		return title
	}
}
