package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// lessonWordQuizView asks for the course word that a meaning says or, in
// domain.LessonWordListening, for what a played word means.
type lessonWordQuizView struct {
	Direction string
	Prompt    string
	Answer    string
	Options   []string
	ItemKey   string
	Lesson    int
	NextHref  string
	// PromptAudio marks a listening question: Speech is read aloud and Prompt
	// waits for the result.
	PromptAudio bool
	Speech      string
	// Typable lets a learner whose settings choose typing spell the answer
	// instead of picking it.
	Typable bool
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	// First and Reading: see vocabQuizView.First. Reading, the word's
	// pronunciation, is sent only with First, as the question would give it
	// away.
	First   bool
	Reading string
}

type lessonWordAnswerView struct {
	Direction string
	Correct   bool
	Picked    string
	Answer    string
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
	courses []course.Course
}

func (h *Handler) loadLearnerWords(ctx context.Context, userID int64) (learnerWords, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerWords{}, err
	}
	return learnerWords{courses: courses}, nil
}

// reached returns the words of every course up to the lesson it has reached.
func (l learnerWords) reached() []course.Word {
	var out []course.Word
	for _, c := range l.courses {
		out = append(out, c.Words(c.CurrentLesson, false)...)
	}
	return out
}

// all returns every word of every course, reached or not.
func (l learnerWords) all() []course.Word {
	var out []course.Word
	for _, c := range l.courses {
		out = append(out, c.Words(c.LastLesson(), false)...)
	}
	return out
}

// course returns every word of the course with the given ID, the pool a
// question's wrong options come from.
func (l learnerWords) course(id int64) []course.Word {
	for _, c := range l.courses {
		if c.ID == id {
			return c.Words(c.LastLesson(), false)
		}
	}
	return nil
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

// focusLessonWord asks for one word in the direction of its card.
func focusLessonWord(key, direction string) []drillAsk[course.Word] {
	if direction != domain.LessonWordListening {
		direction = domain.LessonWordRecall
	}
	return []drillAsk[course.Word]{{direction, practice.Focus[course.Word](key)}}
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
	} else {
		pool = words.reached()
	}
	direction, now := query.Get("direction"), time.Now()
	asks := roundAsks(direction,
		drillAsk[course.Word]{domain.LessonWordRecall, h.scheduler.LessonWordPicker(r.Context(), userID, now)},
		drillAsk[course.Word]{domain.LessonWordListening, h.scheduler.LessonWordListeningPicker(r.Context(), userID, now)})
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
	h.renderLessonWordQuestion(w, r, userID, words, pool, asks, lessonWordNextHref(direction, scope), lessonWordContext{teach: true})
}

// lessonWordContext is where a question is asked.
type lessonWordContext struct {
	// queue marks a review-queue question.
	queue bool
	// teach shows a word the learner has never answered before asking it, which
	// a review or a lesson check must not.
	teach bool
}

func (h *Handler) renderLessonWordQuestion(w http.ResponseWriter, r *http.Request, userID int64, words learnerWords, pool []course.Word, asks []drillAsk[course.Word], nextHref string, at lessonWordContext) {
	q, direction, ok, err := nextQuestion(pool, asks, func(word course.Word, direction string) (practice.LessonWordQuestion, bool) {
		if direction == domain.LessonWordListening {
			return practice.GenerateLessonWordListening(word, words.course(word.Course))
		}
		return practice.GenerateLessonWord(word, words.course(word.Course))
	})
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		if at.queue {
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
		FromDueQueue: at.queue,
	}
	if direction == domain.LessonWordListening {
		view.PromptAudio, view.Speech = true, q.Word.Text
	} else {
		view.Typable = true
		if at.teach && h.scheduler.NeverAnswered(r.Context(), userID, domain.ItemLessonWord, q.Word.ItemKey()) {
			view.First, view.Reading = true, q.Word.Reading
		}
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
	direction, prompt, answer, input := domain.LessonWordRecall, word.Meaning, word.Text, webpart.InputMode(r.PostFormValue("input"))
	if r.PostFormValue("direction") == domain.LessonWordListening {
		direction, prompt, answer, input = domain.LessonWordListening, word.Text, word.Meaning, webpart.InputChoice
	}
	isCorrect := picked == answer || input == webpart.InputType && matchesTyped(picked, answer)
	if !h.recordAnswer(w, r, userID, domain.ItemLessonWord, direction, word.ItemKey(), isCorrect, input.History()) {
		return
	}
	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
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

// lessonWordOptions is how many words a question shows, so a drill below it
// has nothing to ask.
const lessonWordOptions = 4

// lessonWordProgress counts the learned words of every course up to the
// lesson it has reached. ok is false below the four words a question needs,
// so the home screen leaves the drill out.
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
	return webpart.PoolProgress(ctx, h.scheduler, userID, domain.ItemLessonWord, keys), true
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

func (h *Handler) lessonWordDrill() webpart.Drill {
	return webpart.Drill{
		Kind:      domain.ItemLessonWord,
		Title:     "課本單字",
		TitleEN:   "Lesson Words",
		CourseKey: course.WordKey,
		Enabled:   h.coursesEnabled,
		Available: func() bool { return h.courses != nil },
		Coverage:  h.lessonWordProgress,
		Quiz:      h.handleLessonWordQuiz,
		Answer:    h.handleLessonWordAnswer,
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
			h.renderLessonWordQuestion(w, r, userID, words, words.all(), focusLessonWord(due.ItemKey, due.Direction), nextHref, lessonWordContext{queue: queue})
		},
		RetryHref: func(key, direction string, _ bool) string {
			href := "/ui/quiz?kind=lesson_word&focus=" + url.QueryEscape(key)
			if direction == domain.LessonWordListening {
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
