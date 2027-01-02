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
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

type lessonWordQuizView struct {
	Direction    string
	Prompt       string
	Answer       string
	Options      []string
	ItemKey      string
	Lesson       int
	NextHref     string
	PromptAudio  bool
	Speech       string
	Typable      bool
	FromDueQueue bool
	First        bool
	Reading      string
}

type lessonWordAnswerView struct {
	Direction string
	Correct   bool
	Picked    string
	Answer    string
	Reading   string
	Prompt    string
	Speech    string
	NextHref  string
}

type learnerWords struct {
	courses []course.Course
	own     []course.Word
}

func (h *Handler) loadLearnerWords(ctx context.Context, userID int64) (learnerWords, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerWords{}, err
	}
	words := learnerWords{courses: courses}
	own, err := h.ownWords.Words(ctx, userID)
	if err != nil {
		return learnerWords{}, fmt.Errorf("load own words: %w", err)
	}
	taken := map[string]bool{}
	for _, w := range words.all() {
		taken[w.ItemKey()] = true
	}
	for _, w := range own {
		if !taken[w.ItemKey()] {
			words.own = append(words.own, w)
		}
	}
	return words, nil
}

func (l learnerWords) reached() []course.Word {
	var out []course.Word
	for _, c := range l.courses {
		out = append(out, c.Words(c.CurrentLesson, false)...)
	}
	return append(out, l.own...)
}

func (l learnerWords) all() []course.Word {
	var out []course.Word
	for _, c := range l.courses {
		out = append(out, c.Words(c.LastLesson(), false)...)
	}
	return append(out, l.own...)
}

func (l learnerWords) optionsFor(word course.Word) []course.Word {
	for _, c := range l.courses {
		if c.ID == word.Course {
			return c.Words(c.LastLesson(), false)
		}
	}
	if drill.CanAskLessonWord(word, l.own) {
		return l.own
	}
	borrowed := l.all()
	for i := range borrowed {
		borrowed[i].Course = word.Course
	}
	return borrowed
}

func (l learnerWords) first(marks map[string]string) []course.Word {
	var out []course.Word
	for _, w := range l.all() {
		if marks[w.ItemKey()] == study.MarkNext {
			out = append(out, w)
		}
	}
	return out
}

func (l learnerWords) find(key string) (course.Word, bool) {
	for _, w := range l.all() {
		if w.ItemKey() == key {
			return w, true
		}
	}
	return course.Word{}, false
}

func lessonWordNextHref(direction string, scope webpart.CourseScope) string {
	return "/ui/quiz?kind=lesson_word" + mixedQuery(direction) + scope.Query()
}

func focusLessonWord(key, direction string) []drillAsk[course.Word] {
	if direction != drill.LessonWordListening {
		direction = drill.LessonWordRecall
	}
	return []drillAsk[course.Word]{{direction, drill.Focus[course.Word](key)}}
}

func (h *Handler) handleLessonWordQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if !h.coursesEnabled(w, r) {
		return
	}
	words, err := h.loadLearnerWords(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course words", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []course.Word
	if scoped {
		found := false
		for _, c := range words.courses {
			if c.ID == scope.Course {
				pool, found = c.Words(scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
		if scope.Plan {
			pool = append(pool, words.first(h.scheduler.MarksFor(r.Context(), userID))...)
		}
	} else {
		pool = words.reached()
	}
	direction, now := query.Get("direction"), time.Now()
	scheduler := h.scheduler
	if scope.Plan {
		scheduler = scheduler.From(study.BucketDue)
	}
	asks := roundAsks(direction,
		drillAsk[course.Word]{drill.LessonWordRecall, drill.LessonWordPicker(r.Context(), scheduler, userID, now)},
		drillAsk[course.Word]{drill.LessonWordListening, drill.LessonWordListeningPicker(r.Context(), scheduler, userID, now)})
	if scope.Plan {
		fresh := drill.LessonWordPicker(r.Context(), h.scheduler.From(study.BucketNew), userID, now)
		asks = append([]drillAsk[course.Word]{{drill.LessonWordRecall, fresh}}, asks...)
	}
	if focus := query.Get("focus"); focus != "" {
		asks = focusLessonWord(focus, direction)
		if !scoped {
			pool = words.all()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no words to practise")
		return
	}
	h.renderLessonWordQuestion(w, r, userID, words, pool, asks, lessonWordNextHref(direction, scope), webpart.Asking{Teach: true})
}

func (h *Handler) renderLessonWordQuestion(w http.ResponseWriter, r *http.Request, userID int64, words learnerWords, pool []course.Word, asks []drillAsk[course.Word], nextHref string, at webpart.Asking) {
	q, direction, ok, err := nextQuestion(pool, asks, func(word course.Word, direction string) (drill.LessonWordQuestion, bool) {
		if direction == drill.LessonWordListening {
			return drill.GenerateLessonWordListening(word, words.optionsFor(word))
		}
		return drill.GenerateLessonWord(word, words.optionsFor(word))
	})
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		if at.Queue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	view := lessonWordQuizView{
		Direction:    direction,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		ItemKey:      q.Word.ItemKey(),
		Lesson:       q.Word.Lesson,
		NextHref:     nextHref,
		FromDueQueue: at.Queue,
	}
	if direction == drill.LessonWordListening {
		view.PromptAudio, view.Speech = true, q.Word.Text
	} else {
		view.Typable = true
		if at.Teach && h.scheduler.NeverAnswered(r.Context(), userID, drill.KindLessonWord, q.Word.ItemKey()) {
			view.First, view.Reading = true, q.Word.Reading
		}
	}
	if err := h.render(w, r, "lesson_word_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render lesson word quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) handleLessonWordAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !h.coursesEnabled(w, r) {
		return
	}
	words, err := h.loadLearnerWords(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course words", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	word, ok := words.find(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	direction, prompt, answer, input := drill.LessonWordRecall, word.Meaning, word.Text, webpart.InputMode(r.PostFormValue("input"))
	if r.PostFormValue("direction") == drill.LessonWordListening {
		direction, prompt, answer, input = drill.LessonWordListening, word.Text, word.Meaning, webpart.InputChoice
	}
	isCorrect := picked == answer || input == webpart.InputType && matchesTyped(picked, answer)
	if !h.recordAnswer(w, r, userID, drill.KindLessonWord, direction, word.ItemKey(), isCorrect, input.History()) {
		return
	}
	nextHref := lessonWordNextHref("", webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "lesson_word_result", isCorrect, lessonWordAnswerView{
		Direction: direction,
		Correct:   isCorrect,
		Picked:    picked,
		Answer:    answer,
		Reading:   word.Reading,
		Prompt:    prompt,
		Speech:    word.Text,
		NextHref:  nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render lesson word result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

const lessonWordOptions = 4

func (h *Handler) lessonWordProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	if h.courses == nil {
		return webpart.Progress{}, false
	}
	words, err := h.loadLearnerWords(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course words for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := words.reached()
	if len(reached) < lessonWordOptions {
		return webpart.Progress{}, false
	}
	if h.scheduler == nil {
		return webpart.Progress{}, true
	}
	keys := make([]string, len(reached))
	for i, word := range reached {
		keys[i] = word.ItemKey()
	}
	return webpart.PoolProgress(ctx, h.scheduler, userID, drill.KindLessonWord, keys), true
}

func (h *Handler) lessonWordKeys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	words, err := h.loadLearnerWords(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load course words: %w", err)
	}
	keys := map[string]struct{}{}
	for _, word := range words.all() {
		keys[word.ItemKey()] = struct{}{}
	}
	return keys, nil
}

func (h *Handler) lessonWordDrill() webpart.Drill {
	return webpart.Drill{
		Kind:      drill.KindLessonWord,
		Title:     "課本單字",
		TitleEN:   "Lesson Words",
		CourseKey: course.WordKey,
		Enabled:   h.coursesEnabled,
		Available: func() bool { return h.courses != nil },
		Coverage:  h.lessonWordProgress,
		Quiz:      h.handleLessonWordQuiz,
		Answer:    h.handleLessonWordAnswer,
		CheckAs:   func(context.Context, int64, string) string { return drill.LessonWordRecall },
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(h.lessonWordKeys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			words, err := h.loadLearnerWords(r.Context(), userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course words for the due queue", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			h.renderLessonWordQuestion(w, r, userID, words, words.all(), focusLessonWord(due.ItemKey, due.Direction), nextHref, webpart.Asking{Queue: queue})
		},
		DetailHref: h.courseWordHref,
		RetryHref: func(key, direction string, _ bool) string {
			href := "/ui/quiz?kind=lesson_word&focus=" + url.QueryEscape(key)
			if direction == drill.LessonWordListening {
				href += "&direction=" + direction
			}
			return href
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return lessonWordNextHref(r.PostFormValue("direction"), scope)
		},
	}
}
