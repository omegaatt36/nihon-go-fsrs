package japanese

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
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
)

type grammarSentenceView struct {
	Key         string
	Prefix      string
	Answer      string
	Suffix      string
	Translation string
	Level       string
}

type grammarExampleView struct {
	JA    string
	ZH    string
	Audio string
}

type GrammarQuizView struct {
	Direction    string
	Prompt       string
	Answer       string
	Options      []string
	ItemKey      string
	Lesson       int
	Title        string
	Sentence     grammarSentenceView
	NextHref     string
	FromDueQueue bool
	First        bool
	Pattern      string
	Note         string
	Example      *grammarExampleView
}

type GrammarAnswerView struct {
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
	courses []course.Course
	catalog *domain.Catalog
	locale  string
}

func (d grammarDrill) load(ctx context.Context, userID int64, locale string) (learnerGrammar, error) {
	courses, err := d.Courses(ctx, userID)
	if err != nil {
		return learnerGrammar{}, err
	}
	return learnerGrammar{courses: courses, catalog: d.catalog, locale: locale}, nil
}

func (l learnerGrammar) reached() []course.CourseGrammar {
	var out []course.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseGrammar(c, c.CurrentLesson, false)...)
	}
	return append(out, l.catalog.OpenGrammarDrill(l.locale)...)
}

func (l learnerGrammar) all() []course.CourseGrammar {
	var out []course.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseGrammar(c, c.LastLesson(), false)...)
	}
	return append(out, l.catalog.OpenGrammarDrill(l.locale)...)
}

func (l learnerGrammar) find(key string) (course.CourseGrammar, bool) {
	for _, g := range l.all() {
		if g.ItemKey() == key {
			return g, true
		}
	}
	return course.CourseGrammar{}, false
}

func (d grammarDrill) keys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	grammar, err := d.load(ctx, userID, "")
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

func (d grammarDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	grammar, err := d.load(r.Context(), userID, webpart.RequestLocale(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []course.CourseGrammar
	if scoped {
		if !d.CoursesEnabled(w, r) {
			return
		}
		found := false
		for _, c := range grammar.courses {
			if c.ID == scope.Course {
				pool, found = d.catalog.CourseGrammar(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			webpart.RenderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = grammar.reached()
	}

	scheduler := d.Scheduler()
	if scope.Plan {
		scheduler = scheduler.From(study.BucketExtra, study.BucketDue)
	}
	pick := jpquiz.GrammarPicker(r.Context(), scheduler, userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = drill.Focus[course.CourseGrammar](focus)
		if !scoped {
			pool = grammar.all()
		}
	}
	if len(pool) == 0 {
		webpart.RenderError(w, r, http.StatusNotFound, "no grammar to practise")
		return
	}
	d.renderQuestion(w, r, userID, pool, pick, grammarNextHref(scope), webpart.Asking{Teach: true})
}

func (d grammarDrill) renderQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []course.CourseGrammar, pick drill.PickFunc[course.CourseGrammar], nextHref string, at webpart.Asking) {
	i, err := pick(pool)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q jpquiz.GrammarQuestion
	if ok {
		q, ok = jpquiz.GenerateGrammar(pool[i])
	}
	if !ok {
		if at.Queue {
			d.RenderDueUnavailable(w, r)
		} else {
			d.RenderPlanUnavailable(w, r, userID)
		}
		return
	}
	e := q.Example
	view := GrammarQuizView{
		Direction: domain.GrammarFill,
		Prompt:    e.Before + "（　）" + e.After,
		Answer:    q.Answer,
		Options:   q.Options,
		ItemKey:   q.Point.Key,
		Lesson:    q.Point.Lesson,
		Title:     q.Point.Title,
		Sentence: grammarSentenceView{
			Key:         q.Point.Key,
			Prefix:      e.Before,
			Answer:      e.Blank,
			Suffix:      e.After,
			Translation: e.Meaning,
		},
		NextHref:     nextHref,
		FromDueQueue: at.Queue,
	}
	if at.Teach && d.Scheduler().NeverAnswered(r.Context(), userID, domain.ItemGrammar, pool[i].ItemKey()) {
		view.First, view.Pattern, view.Note = true, q.Point.Pattern, q.Point.Note
		view.Example = d.lessonExample(pool[i], e)
	}
	if err := d.Render(w, r, "grammar_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar quiz", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (d grammarDrill) lessonExample(g course.CourseGrammar, asked course.GrammarBlank) *grammarExampleView {
	for _, e := range g.Examples {
		if e.Target != asked.Target {
			return &grammarExampleView{JA: e.Target, ZH: e.Meaning, Audio: d.catalog.GrammarAudio(g.Point.Key, e.Target)}
		}
	}
	return nil
}

func (d grammarDrill) answer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	grammar, err := d.load(r.Context(), userID, webpart.RequestLocale(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	g, ok := grammar.find(r.PostFormValue("key"))
	if !ok {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	prefix, suffix, picked := r.PostFormValue("prefix"), r.PostFormValue("suffix"), r.PostFormValue("picked")
	example, found, isCorrect := grammarExample(g.Examples, prefix, suffix, r.PostFormValue("zh"), picked)
	if !found {
		webpart.RenderError(w, r, http.StatusBadRequest, "unknown sentence")
		return
	}

	if !d.RecordAnswer(w, r, userID, domain.ItemGrammar, domain.GrammarFill, g.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	nextHref := grammarNextHref(webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := d.RenderAnswer(w, r, userID, "grammar_result", isCorrect, GrammarAnswerView{
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   example.Blank,
		Prompt:   example.Meaning,
		Title:    g.Point.Title,
		Pattern:  g.Point.Pattern,
		Note:     g.Point.Note,
		Audio:    d.catalog.GrammarAudio(g.Point.Key, example.Target),
		Speech:   example.Target,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func grammarExample(examples []course.GrammarBlank, prefix, suffix, zh, picked string) (course.GrammarBlank, bool, bool) {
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

type grammarDrill struct{ host }

func newGrammarDrill(h host) webpart.Drill {
	d := grammarDrill{h}
	return webpart.Drill{
		Kind:    domain.ItemGrammar,
		Title:   "文法",
		TitleEN: "Grammar",
		Label:   d.label,
		Enabled: func(w http.ResponseWriter, r *http.Request) bool {
			return len(d.catalog.OpenGrammarDrill("")) > 0 || d.CoursesEnabled(w, r)
		},
		Available: func() bool { return d.HasCourses() || len(d.catalog.OpenGrammarDrill("")) > 0 },
		Coverage:  d.progress,
		Quiz:      d.serve,
		Answer:    d.answer,
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(d.keys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			grammar, err := d.load(r.Context(), userID, webpart.RequestLocale(r))
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course grammar for the due queue", "error", err)
				webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			d.renderQuestion(w, r, userID, grammar.all(), drill.Focus[course.CourseGrammar](due.ItemKey), nextHref, webpart.Asking{Queue: queue})
		},
		RetryHref: func(key, _ string, _ bool) string {
			return grammarNextHref(webpart.CourseScope{}) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return grammarNextHref(scope)
		},
		Lesson: webpart.LessonPart{Step: "grammar", Keys: d.lessonKeys, Direction: domain.GrammarFill, Goal: domain.DailyGrammar, Questions: 1},
	}
}

func (d grammarDrill) lessonKeys(c course.Course) func(lesson int) []string {
	return func(lesson int) []string {
		var keys []string
		for _, g := range d.catalog.CourseGrammar(c, lesson, true) {
			if jpquiz.CanAskGrammar(g) {
				keys = append(keys, g.ItemKey())
			}
		}
		return keys
	}
}

func (d grammarDrill) progress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	grammar, err := d.load(ctx, userID, "")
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
	return webpart.PoolProgress(ctx, d.Scheduler(), userID, domain.ItemGrammar, keys), true
}

func (d grammarDrill) label(key string) string {
	if p, ok := d.catalog.Grammar.PointByKey(key); ok {
		return "第 " + strconv.Itoa(p.Lesson) + " 課：" + p.Title
	}
	if title, ok := d.catalog.OpenGrammar.Title(key, ""); ok {
		return title
	}
	return key
}
