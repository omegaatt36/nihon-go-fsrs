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
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// grammarSentenceView is a textbook sentence with the grammar point's form
// blanked; it has the cloze drill's shape so the frontend draws it the same way.
type grammarSentenceView struct {
	Key         string
	Prefix      string
	Answer      string
	Suffix      string
	Translation string
	Level       string
}

// grammarExampleView is a sentence that shows a grammar point in use.
type grammarExampleView struct {
	JA    string
	ZH    string
	Audio string
}

// GrammarQuizView asks for the form that fills a grammar point's blank.
type GrammarQuizView struct {
	Direction string
	Prompt    string
	Answer    string
	Options   []string
	ItemKey   string
	Lesson    int
	// Title names the grammar point; the explanation waits for the result,
	// unless the learner meets the point for the first time.
	Title    string
	Sentence grammarSentenceView
	NextHref string
	// FromDueQueue — see KanaQuizView.FromDueQueue.
	FromDueQueue bool
	// First is set when the learner has never answered the point, so the app
	// teaches it before it asks. Pattern, Note and Example come only with it.
	First   bool
	Pattern string
	Note    string
	// Example is another sentence of the point than the one asked, so the
	// lesson does not give the answer away; nil when the point has no other.
	Example *grammarExampleView
}

type GrammarAnswerView struct {
	Correct bool
	Picked  string
	Answer  string
	Prompt  string
	// Title, Pattern and Note explain the point after every answer.
	Title   string
	Pattern string
	Note    string
	// Audio is the recorded clip when present; Speech is the fallback text to synthesize.
	Audio    string
	Speech   string
	NextHref string
}

// learnerGrammar is every grammar point the learner's courses hold.
type learnerGrammar struct {
	courses []course.Course
	catalog *domain.Catalog
	// locale picks the language of the textbook-free points; it only matters
	// to a question shown or scored.
	locale string
}

func (d grammarDrill) load(ctx context.Context, userID int64, locale string) (learnerGrammar, error) {
	courses, err := d.Courses(ctx, userID)
	if err != nil {
		return learnerGrammar{}, err
	}
	return learnerGrammar{courses: courses, catalog: d.Catalog(), locale: locale}, nil
}

// reached returns the grammar points of every course up to the lesson it has
// reached, then the textbook-free points, which need no course.
func (l learnerGrammar) reached() []domain.CourseGrammar {
	var out []domain.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseGrammar(c, c.CurrentLesson, false)...)
	}
	return append(out, l.catalog.OpenGrammarDrill(l.locale)...)
}

// all returns every grammar point of every course, reached or not, and the
// textbook-free points.
func (l learnerGrammar) all() []domain.CourseGrammar {
	var out []domain.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseGrammar(c, c.LastLesson(), false)...)
	}
	return append(out, l.catalog.OpenGrammarDrill(l.locale)...)
}

// find returns the first course's grammar point with the given key.
func (l learnerGrammar) find(key string) (domain.CourseGrammar, bool) {
	for _, g := range l.all() {
		if g.ItemKey() == key {
			return g, true
		}
	}
	return domain.CourseGrammar{}, false
}

// keys returns the progress keys of every grammar point a learner can be asked.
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

// serve asks a grammar cloze from one course's lessons when the URL names a
// course, otherwise from every course up to its current lesson and the
// textbook-free points.
func (d grammarDrill) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	grammar, err := d.load(r.Context(), userID, webpart.RequestLocale(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []domain.CourseGrammar
	if scoped {
		if !d.CoursesEnabled(w, r) {
			return
		}
		found := false
		for _, c := range grammar.courses {
			if c.ID == scope.Course {
				pool, found = d.Catalog().CourseGrammar(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			webpart.RenderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = grammar.reached()
	}

	pick := d.Scheduler().GrammarPicker(r.Context(), userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = practice.Focus[domain.CourseGrammar](focus)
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

func (d grammarDrill) renderQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []domain.CourseGrammar, pick practice.PickFunc[domain.CourseGrammar], nextHref string, at webpart.Asking) {
	i, err := pick(pool)
	if err != nil {
		d.RenderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q practice.GrammarQuestion
	if ok {
		q, ok = practice.GenerateGrammar(pool[i])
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

// lessonExample returns a sentence of g other than the one asked, to show while
// the point is taught.
func (d grammarDrill) lessonExample(g domain.CourseGrammar, asked domain.GrammarBlank) *grammarExampleView {
	for _, e := range g.Examples {
		if e.Target != asked.Target {
			return &grammarExampleView{JA: e.Target, ZH: e.Meaning, Audio: d.Catalog().GrammarAudio(g.Point.Key, e.Target)}
		}
	}
	return nil
}

// answer scores the pick against the sentence the question showed, found again
// by its text around the blank.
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

	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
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
		Audio:    d.Catalog().GrammarAudio(g.Point.Key, example.Target),
		Speech:   example.Target,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar result", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// grammarExample finds the example an answer is about by its blanked frame and,
// when the form names it, its translation, and reports whether picked fills it.
// The first match is the one the drill asked; a repeat of it (あれは何ですか。
// after それは何ですか。, both 那個是什麼？) cannot be told apart from it, so its
// blank is a right answer too, shown with its own sentence.
func grammarExample(examples []domain.GrammarBlank, prefix, suffix, zh, picked string) (domain.GrammarBlank, bool, bool) {
	var asked domain.GrammarBlank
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

// grammarDrill asks for the form that fills a grammar point's blank, from the
// learner's textbooks and the built-in points.
type grammarDrill struct{ webpart.Host }

func newGrammarDrill(h webpart.Host) webpart.Drill {
	d := grammarDrill{h}
	return webpart.Drill{
		Kind:    domain.ItemGrammar,
		Title:   "文法",
		TitleEN: "Grammar",
		Label:   d.label,
		Enabled: func(w http.ResponseWriter, r *http.Request) bool {
			// Textbook-free grammar needs no course store.
			return len(d.Catalog().OpenGrammarDrill("")) > 0 || d.CoursesEnabled(w, r)
		},
		Available: func() bool { return d.HasCourses() || len(d.Catalog().OpenGrammarDrill("")) > 0 },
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
			d.renderQuestion(w, r, userID, grammar.all(), practice.Focus[domain.CourseGrammar](due.ItemKey), nextHref, webpart.Asking{Queue: queue})
		},
		RetryHref: func(key, _ string, _ bool) string {
			return grammarNextHref(webpart.CourseScope{}) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return grammarNextHref(scope)
		},
	}
}

// progress counts the learned grammar points of every course up to the lesson
// it has reached, plus the textbook-free points. ok is false when there is no
// point to ask, so the home screen leaves the drill out.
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
	if p, ok := d.Catalog().Grammar.PointByKey(key); ok {
		return "第 " + strconv.Itoa(p.Lesson) + " 課：" + p.Title
	}
	if title, ok := d.Catalog().OpenGrammar.Title(key, ""); ok {
		return title
	}
	return key
}
