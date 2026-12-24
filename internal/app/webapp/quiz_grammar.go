package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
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

// grammarQuizView asks for the form that fills a grammar point's blank.
type grammarQuizView struct {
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
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	// First is set when the learner has never answered the point, so the app
	// teaches it before it asks. Pattern, Note and Example come only with it.
	First   bool
	Pattern string
	Note    string
	// Example is another sentence of the point than the one asked, so the
	// lesson does not give the answer away; nil when the point has no other.
	Example *courseExampleView
}

type grammarAnswerView struct {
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

// grammarNoteView is one grammar point on the course page, with the lesson's
// sentences that use it.
type grammarNoteView struct {
	Key      string
	Title    string
	Pattern  string
	Note     string
	Examples []courseExampleView
}

// grammarReached returns the grammar points of every course up to the lesson
// it has reached, then the textbook-free points, which need no course.
func (l learnerSentences) grammarReached() []domain.CourseGrammar {
	var out []domain.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseGrammar(c, c.CurrentLesson, false)...)
	}
	return append(out, l.catalog.OpenGrammarDrill(l.locale)...)
}

// grammarAll returns every grammar point of every course, reached or not, and
// the textbook-free points.
func (l learnerSentences) grammarAll() []domain.CourseGrammar {
	var out []domain.CourseGrammar
	for _, c := range l.courses {
		out = append(out, l.catalog.CourseGrammar(c, maxLesson(c), false)...)
	}
	return append(out, l.catalog.OpenGrammarDrill(l.locale)...)
}

// grammarFind returns the first course's grammar point with the given key.
func (l learnerSentences) grammarFind(key string) (domain.CourseGrammar, bool) {
	for _, g := range l.grammarAll() {
		if g.ItemKey() == key {
			return g, true
		}
	}
	return domain.CourseGrammar{}, false
}

// loadLearnerGrammar loads the learner's courses with the request's locale, so
// textbook-free points are explained and translated in the learner's language.
func (h *Handler) loadLearnerGrammar(r *http.Request, userID int64) (learnerSentences, error) {
	sentences, err := h.loadLearnerSentences(r.Context(), userID)
	sentences.locale = webpart.RequestLocale(r)
	return sentences, err
}

// grammarKeys returns the progress keys of every grammar point a learner can be asked.
func (h *Handler) grammarKeys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load course grammar: %w", err)
	}
	keys := map[string]struct{}{}
	for _, g := range sentences.grammarAll() {
		keys[g.ItemKey()] = struct{}{}
	}
	return keys, nil
}

// grammarNotes lists a lesson's grammar points for the course page.
func (h *Handler) grammarNotes(c course.Course, lesson int) []grammarNoteView {
	var out []grammarNoteView
	for _, g := range h.catalog.CourseGrammar(c, lesson, true) {
		v := grammarNoteView{Key: g.ItemKey(), Title: g.Point.Title, Pattern: g.Point.Pattern, Note: g.Point.Note}
		for _, e := range g.Examples {
			v.Examples = append(v.Examples, courseExampleView{JA: e.Target, ZH: e.Meaning, Audio: h.catalog.GrammarAudio(g.Point.Key, e.Target)})
		}
		out = append(out, v)
	}
	return out
}

func grammarNextHref(scope webpart.CourseScope) string {
	return "/ui/quiz?kind=grammar" + scope.Query()
}

// handleGrammarQuiz serves a grammar cloze from one course's lessons when the
// URL names a course, otherwise from every course up to its current lesson and
// the textbook-free points.
func (h *Handler) handleGrammarQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	sentences, err := h.loadLearnerGrammar(r, userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []domain.CourseGrammar
	if scoped {
		if !h.coursesEnabled(w, r) {
			return
		}
		found := false
		for _, c := range sentences.courses {
			if c.ID == scope.Course {
				pool, found = h.catalog.CourseGrammar(c, scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = sentences.grammarReached()
	}

	pick := h.scheduler.GrammarPicker(r.Context(), userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = practice.Focus[domain.CourseGrammar](focus)
		if !scoped {
			pool = sentences.grammarAll()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no grammar to practise")
		return
	}
	h.renderGrammarQuestion(w, r, userID, pool, pick, grammarNextHref(scope), false)
}

func (h *Handler) renderGrammarQuestion(w http.ResponseWriter, r *http.Request, userID int64, pool []domain.CourseGrammar, pick practice.PickFunc[domain.CourseGrammar], nextHref string, fromDueQueue bool) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q practice.GrammarQuestion
	if ok {
		q, ok = practice.GenerateGrammar(pool[i])
	}
	if !ok {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	e := q.Example
	view := grammarQuizView{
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
		FromDueQueue: fromDueQueue,
	}
	if !fromDueQueue && h.scheduler.NeverAnswered(r.Context(), userID, domain.ItemGrammar, pool[i].ItemKey()) {
		view.First, view.Pattern, view.Note = true, q.Point.Pattern, q.Point.Note
		view.Example = h.grammarLessonExample(pool[i], e)
	}
	if err := h.render(w, r, "grammar_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// grammarLessonExample returns a sentence of g other than the one asked, to
// show while the point is taught.
func (h *Handler) grammarLessonExample(g domain.CourseGrammar, asked domain.GrammarBlank) *courseExampleView {
	for _, e := range g.Examples {
		if e.Target != asked.Target {
			return &courseExampleView{JA: e.Target, ZH: e.Meaning, Audio: h.catalog.GrammarAudio(g.Point.Key, e.Target)}
		}
	}
	return nil
}

// handleGrammarAnswer scores the pick against the sentence the question showed,
// found again by its text around the blank.
func (h *Handler) handleGrammarAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	sentences, err := h.loadLearnerGrammar(r, userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course grammar", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	g, ok := sentences.grammarFind(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	prefix, suffix, picked := r.PostFormValue("prefix"), r.PostFormValue("suffix"), r.PostFormValue("picked")
	example, found, isCorrect := grammarExample(g.Examples, prefix, suffix, r.PostFormValue("zh"), picked)
	if !found {
		renderError(w, r, http.StatusBadRequest, "unknown sentence")
		return
	}

	if !h.recordAnswer(w, r, userID, domain.ItemGrammar, domain.GrammarFill, g.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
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
		Audio:    h.catalog.GrammarAudio(g.Point.Key, example.Target),
		Speech:   example.Target,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render grammar result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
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

func (h *Handler) grammarDrill() webpart.Drill {
	return webpart.Drill{
		Kind:    domain.ItemGrammar,
		Title:   "文法",
		TitleEN: "Grammar",
		Label:   h.grammarLabel,
		Enabled: func(w http.ResponseWriter, r *http.Request) bool {
			// Textbook-free grammar needs no course store.
			return len(h.catalog.OpenGrammarDrill("")) > 0 || h.coursesEnabled(w, r)
		},
		Available: func() bool { return h.courses != nil || len(h.catalog.OpenGrammarDrill("")) > 0 },
		Coverage:  h.grammarProgress,
		Quiz:      h.handleGrammarQuiz,
		Answer:    h.handleGrammarAnswer,
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(h.grammarKeys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			sentences, err := h.loadLearnerGrammar(r, userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course grammar for the due queue", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			h.renderGrammarQuestion(w, r, userID, sentences.grammarAll(), practice.Focus[domain.CourseGrammar](due.ItemKey), nextHref, queue)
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
