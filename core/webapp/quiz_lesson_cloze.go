package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const (
	clozeStep = "cloze"
	clozeGoal = 3
)

type gapView struct {
	Prefix      string
	Answer      string
	Suffix      string
	Translation string
}

type lessonClozeQuizView struct {
	Direction    string
	Prompt       string
	Sentence     gapView
	Answer       string
	Options      []string
	ItemKey      string
	Lesson       int
	NextHref     string
	FromDueQueue bool
	First        bool
	Audio        string
	Speech       string
	Reading      string
	Meaning      string
}

type lessonClozeAnswerView struct {
	Correct  bool
	Picked   string
	Answer   string
	Prompt   string
	Title    string
	Reading  string
	Meaning  string
	Audio    string
	Speech   string
	NextHref string
}

type courseClozes struct {
	course course.Course
	book   drill.ClozeBook
}

type learnerClozes []courseClozes

func (h *Handler) clozeBook(c course.Course) drill.ClozeBook {
	return drill.NewClozeBook(c, h.textbook.Forms)
}

func (h *Handler) loadLearnerClozes(ctx context.Context, userID int64) (learnerClozes, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out learnerClozes
	for _, c := range courses {
		out = append(out, courseClozes{course: c, book: h.clozeBook(c)})
	}
	return out, nil
}

func (l learnerClozes) reached() []drill.LessonCloze {
	var out []drill.LessonCloze
	for _, c := range l {
		out = append(out, c.book.Items(c.course.CurrentLesson, false)...)
	}
	return out
}

func (l learnerClozes) all() []drill.LessonCloze {
	var out []drill.LessonCloze
	for _, c := range l {
		out = append(out, c.book.Items(c.course.LastLesson(), false)...)
	}
	return out
}

func (l learnerClozes) find(key, before, after string) (drill.LessonCloze, drill.Gap, bool) {
	for _, item := range l.all() {
		if item.ItemKey() == key {
			if gap, ok := item.Gap(before, after); ok {
				return item, gap, true
			}
		}
	}
	return drill.LessonCloze{}, drill.Gap{}, false
}

func (l learnerClozes) ask(item drill.LessonCloze) (drill.LessonClozeQuestion, bool) {
	for _, c := range l {
		if c.course.ID == item.Course {
			return c.book.Ask(item)
		}
	}
	return drill.LessonClozeQuestion{}, false
}

func lessonClozeNextHref(scope webpart.CourseScope) string {
	return "/ui/quiz?kind=lesson_cloze" + scope.Query()
}

func (h *Handler) handleLessonClozeQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if !h.coursesEnabled(w, r) {
		return
	}
	clozes, err := h.loadLearnerClozes(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course words to fill in", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []drill.LessonCloze
	if scoped {
		found := false
		for _, c := range clozes {
			if c.course.ID == scope.Course {
				pool, found = c.book.Items(scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = clozes.reached()
	}

	pick := drill.LessonClozePicker(r.Context(), h.scheduler, userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = drill.Focus[drill.LessonCloze](focus)
		if !scoped {
			pool = clozes.all()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no words to fill in")
		return
	}
	h.renderLessonClozeQuestion(w, r, userID, clozes, pool, pick, lessonClozeNextHref(scope), webpart.Asking{Teach: true})
}

func (h *Handler) renderLessonClozeQuestion(w http.ResponseWriter, r *http.Request, userID int64, clozes learnerClozes, pool []drill.LessonCloze, pick drill.PickFunc[drill.LessonCloze], nextHref string, at webpart.Asking) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q drill.LessonClozeQuestion
	if ok {
		q, ok = clozes.ask(pool[i])
	}
	if !ok {
		if at.Queue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	word, gap := q.Word, q.Gap
	if err := h.render(w, r, "lesson_cloze_quiz", lessonClozeQuizView{
		Direction:    drill.LessonClozeFill,
		Prompt:       gap.Sentence.Meaning,
		Sentence:     gapView{Prefix: gap.Before, Answer: gap.Blank, Suffix: gap.After, Translation: gap.Sentence.Meaning},
		Answer:       gap.Blank,
		Options:      q.Options,
		ItemKey:      word.ItemKey(),
		Lesson:       word.Lesson,
		NextHref:     nextHref,
		FromDueQueue: at.Queue,
		First:        at.Teach && h.neverMet(r.Context(), userID, word.ItemKey()),
		Audio:        h.textbook.LineAudio(gap.Sentence.Target),
		Speech:       word.Text,
		Reading:      word.Reading,
		Meaning:      word.Meaning,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render lesson fill-in quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) neverMet(ctx context.Context, userID int64, key string) bool {
	return h.scheduler.NeverAnswered(ctx, userID, drill.KindLessonWord, key) &&
		h.scheduler.NeverAnswered(ctx, userID, drill.KindLessonCloze, key)
}

func (h *Handler) handleLessonClozeAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !h.coursesEnabled(w, r) {
		return
	}
	clozes, err := h.loadLearnerClozes(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course words to fill in", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	word, gap, ok := clozes.find(r.PostFormValue("key"), r.PostFormValue("prefix"), r.PostFormValue("suffix"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == gap.Blank

	if !h.recordAnswer(w, r, userID, drill.KindLessonCloze, drill.LessonClozeFill, word.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	nextHref := lessonClozeNextHref(webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "lesson_cloze_result", isCorrect, lessonClozeAnswerView{
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   gap.Blank,
		Prompt:   gap.Sentence.Meaning,
		Title:    word.Text,
		Reading:  word.Reading,
		Meaning:  word.Meaning,
		Audio:    h.textbook.LineAudio(gap.Sentence.Target),
		Speech:   gap.Sentence.Target,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render lesson fill-in result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) lessonClozeDrill() webpart.Drill {
	return webpart.Drill{
		Kind:      drill.KindLessonCloze,
		Title:     "課本填空",
		TitleEN:   "Lesson Fill-in",
		Enabled:   h.coursesEnabled,
		Available: func() bool { return h.courses != nil },
		Coverage:  h.lessonClozeProgress,
		Quiz:      h.handleLessonClozeQuiz,
		Answer:    h.handleLessonClozeAnswer,
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			clozes, err := h.loadLearnerClozes(ctx, userID)
			keys := map[string]struct{}{}
			for _, key := range itemKeys(clozes.all()) {
				keys[key] = struct{}{}
			}
			return webpart.AskableIn(keys, err)
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			clozes, err := h.loadLearnerClozes(r.Context(), userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course words to fill in for the due queue", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			h.renderLessonClozeQuestion(w, r, userID, clozes, clozes.all(), drill.Focus[drill.LessonCloze](due.ItemKey), nextHref, webpart.Asking{Queue: queue})
		},
		DetailHref: h.courseWordHref,
		RetryHref: func(key, _ string, _ bool) string {
			return lessonClozeNextHref(webpart.CourseScope{}) + "&focus=" + url.QueryEscape(key)
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return lessonClozeNextHref(scope)
		},
		Lesson: webpart.LessonPart{
			Step: clozeStep,
			Keys: func(c course.Course) func(lesson int) []string {
				book := h.clozeBook(c)
				return func(lesson int) []string { return itemKeys(book.Items(lesson, true)) }
			},
			Goal: clozeGoal, Optional: true, Questions: 1,
		},
	}
}

func itemKeys(items []drill.LessonCloze) []string {
	var keys []string
	for _, item := range items {
		keys = append(keys, item.ItemKey())
	}
	return keys
}

func (h *Handler) lessonClozeProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	if h.courses == nil {
		return webpart.Progress{}, false
	}
	clozes, err := h.loadLearnerClozes(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course words to fill in for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := clozes.reached()
	if len(reached) == 0 {
		return webpart.Progress{}, false
	}
	return webpart.PoolProgress(ctx, h.scheduler, userID, drill.KindLessonCloze, itemKeys(reached)), true
}
