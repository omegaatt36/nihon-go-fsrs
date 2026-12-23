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

// lessonWordQuizView asks for the course word that a meaning says.
type lessonWordQuizView struct {
	Direction string
	Prompt    string
	Answer    string
	Options   []string
	ItemKey   string
	Lesson    int
	NextHref  string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	// First and Reading: see vocabQuizView.First. Reading, the word's
	// pronunciation, is sent only with First, as the question would give it
	// away.
	First   bool
	Reading string
}

type lessonWordAnswerView struct {
	Correct bool
	Picked  string
	Answer  string
	// Reading is the word's pronunciation as the course writes it, such as
	// IPA for English; empty when the course gives none.
	Reading  string
	Prompt   string
	Speech   string
	NextHref string
}

// learnerWords holds the words of a learner's courses, with the lesson each
// course has reached.
type learnerWords struct {
	courses []domain.Course
}

func (h *Handler) loadLearnerWords(ctx context.Context, userID int64) (learnerWords, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerWords{}, err
	}
	return learnerWords{courses: courses}, nil
}

// reached returns the words of every course up to the lesson it has reached.
func (l learnerWords) reached() []domain.CourseWord {
	var out []domain.CourseWord
	for _, c := range l.courses {
		out = append(out, c.Words(c.CurrentLesson, false)...)
	}
	return out
}

// all returns every word of every course, reached or not.
func (l learnerWords) all() []domain.CourseWord {
	var out []domain.CourseWord
	for _, c := range l.courses {
		out = append(out, c.Words(maxLesson(c), false)...)
	}
	return out
}

// course returns every word of the course with the given ID, the pool a
// question's wrong options come from.
func (l learnerWords) course(id int64) []domain.CourseWord {
	for _, c := range l.courses {
		if c.ID == id {
			return c.Words(maxLesson(c), false)
		}
	}
	return nil
}

func (l learnerWords) find(key string) (domain.CourseWord, bool) {
	for _, w := range l.all() {
		if w.ItemKey() == key {
			return w, true
		}
	}
	return domain.CourseWord{}, false
}

func lessonWordNextHref(scope courseScope, scoped bool) string {
	return "/ui/quiz?kind=lesson_word" + scopeQuery(scope, scoped)
}

// handleLessonWordQuiz serves a word from one course's lessons when the URL
// names a course, otherwise from every course up to its current lesson.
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
	scope, scoped := parseCourseScope(query)
	var pool []domain.CourseWord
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
	} else {
		pool = words.reached()
	}
	pick := h.scheduler.LessonWordPicker(r.Context(), userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = practice.Focus[domain.CourseWord](focus)
		if !scoped {
			pool = words.all()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no words to practise")
		return
	}
	h.renderLessonWordQuestion(w, r, userID, words, pool, pick, lessonWordNextHref(scope, scoped), false)
}

func (h *Handler) renderLessonWordQuestion(w http.ResponseWriter, r *http.Request, userID int64, words learnerWords, pool []domain.CourseWord, pick practice.PickFunc[domain.CourseWord], nextHref string, fromDueQueue bool) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q practice.LessonWordQuestion
	if ok {
		q, ok = practice.GenerateLessonWord(pool[i], words.course(pool[i].Course))
	}
	if !ok {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	view := lessonWordQuizView{
		Direction:    domain.LessonWordRecall,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		ItemKey:      q.Word.ItemKey(),
		Lesson:       q.Word.Lesson,
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
	if !fromDueQueue && h.neverAnswered(r.Context(), userID, domain.ItemLessonWord, q.Word.ItemKey()) {
		view.First, view.Reading = true, q.Word.Reading
	}
	if err := h.render(w, r, "lesson_word_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render lesson word quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// handleLessonWordAnswer scores the picked word against the learner's own course.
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
	isCorrect := picked == word.Text
	if !h.recordAnswer(w, r, userID, domain.ItemLessonWord, domain.LessonWordRecall, word.ItemKey(), isCorrect, study.InputChoice) {
		return
	}
	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
	nextHref := lessonWordNextHref(courseScope{}, false)
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "lesson_word_result", isCorrect, lessonWordAnswerView{
		Correct:  isCorrect,
		Picked:   picked,
		Answer:   word.Text,
		Reading:  word.Reading,
		Prompt:   word.Meaning,
		Speech:   word.Text,
		NextHref: nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render lesson word result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// lessonWordOptions is how many words a question shows, so a drill below it
// has nothing to ask.
const lessonWordOptions = 4

// lessonWordProgress counts the learned words of every course up to the
// lesson it has reached. ok is false below the four words a question needs,
// so the home screen leaves the drill out.
func (h *Handler) lessonWordProgress(ctx context.Context, userID int64) (progressView, bool) {
	if h.courses == nil {
		return progressView{}, false
	}
	words, err := h.loadLearnerWords(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course words for home", "error", err)
		return progressView{}, false
	}
	reached := words.reached()
	if len(reached) < lessonWordOptions {
		return progressView{}, false
	}
	if h.scheduler == nil {
		return progressView{}, true
	}
	keys := make([]string, len(reached))
	for i, word := range reached {
		keys[i] = word.ItemKey()
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemLessonWord, keys)), true
}

// lessonWordKeys returns the progress keys of every course word a learner can be asked.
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

var lessonWordDrill = drill{
	kind:    domain.ItemLessonWord,
	title:   "課本單字",
	titleEN: "Lesson Words",
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		return h.coursesEnabled(w, r)
	},
	available: func(h *Handler) bool { return h.courses != nil },
	coverage:  (*Handler).lessonWordProgress,
	quiz:      (*Handler).handleLessonWordQuiz,
	answer:    (*Handler).handleLessonWordAnswer,
	askable: func(h *Handler, ctx context.Context, userID int64) askableFunc {
		return askableIn(h.lessonWordKeys(ctx, userID))
	},
	ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
		words, err := h.loadLearnerWords(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course words for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderLessonWordQuestion(w, r, userID, words, words.all(), practice.Focus[domain.CourseWord](due.ItemKey), nextHref, queue)
	},
	retryHref: func(key, _ string, _ bool) string {
		return "/ui/quiz?kind=lesson_word&focus=" + url.QueryEscape(key)
	},
	againHref: func(r *http.Request) string {
		scope, scoped := parseCourseScope(r.PostForm)
		return lessonWordNextHref(scope, scoped)
	},
}
