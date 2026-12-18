package webapp

import (
	"context"
	"encoding/binary"
	"hash/fnv"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// lessonCheckMaxAge bounds how far back a check's start may lie. An older or
// future start begins a new check, so a stale link never scores answers
// given for something else.
const lessonCheckMaxAge = 24 * time.Hour

// lessonCheckView is a lesson's end-of-lesson check on the home and course
// pages: Ready when the lesson has enough to ask, and the learner's best
// finished check, if any.
type lessonCheckView struct {
	Ready   bool
	Correct int
	Total   int
	Passed  bool
}

// lessonCheckResultView is a finished check on the summary page. Next is the
// lesson to move on to once a check of the lesson the learner is at passes.
type lessonCheckResultView struct {
	Course   int64
	Lesson   int
	Correct  int
	Total    int
	Passed   bool
	Finished bool
	Next     *nextLessonView `json:",omitempty"`
}

// lessonCheckHref starts a check of lesson; the first question adds when it
// started, which the rest of the round keeps.
func lessonCheckHref(course int64, lesson int, since time.Time) string {
	params := url.Values{"kind": {"checkpoint"}, "course": {strconv.FormatInt(course, 10)}, "lesson": {strconv.Itoa(lesson)}}
	if !since.IsZero() {
		params.Set("since", strconv.FormatInt(since.Unix(), 10))
	}
	return "/ui/quiz?" + params.Encode()
}

// lessonCheckRequest is a check named by a quiz or summary request.
type lessonCheckRequest struct {
	course int64
	lesson int
	since  time.Time
}

// parseLessonCheck reads a check's course, lesson and start. A start that is
// missing, older than lessonCheckMaxAge or in the future becomes now.
func parseLessonCheck(v url.Values, now time.Time) (lessonCheckRequest, bool) {
	course, err := strconv.ParseInt(v.Get("course"), 10, 64)
	if err != nil || course <= 0 {
		return lessonCheckRequest{}, false
	}
	lesson, err := strconv.Atoi(v.Get("lesson"))
	if err != nil || lesson < 1 {
		return lessonCheckRequest{}, false
	}
	since := now
	if sec, err := strconv.ParseInt(v.Get("since"), 10, 64); err == nil {
		if t := time.Unix(sec, 0); !t.After(now) && now.Sub(t) <= lessonCheckMaxAge {
			since = t
		}
	}
	return lessonCheckRequest{course: course, lesson: lesson, since: since.Truncate(time.Second)}, true
}

// seed fixes one check's questions for one learner.
func (c lessonCheckRequest) seed(userID int64) uint64 {
	h := fnv.New64a()
	for _, n := range []int64{userID, c.course, int64(c.lesson), c.since.Unix()} {
		_ = binary.Write(h, binary.LittleEndian, n)
	}
	return h.Sum64()
}

// checkableWords reports whether a check may ask a word: one on the word
// list or among the learner's own textbook words that they have not marked
// known.
func (h *Handler) checkableWords(ctx context.Context, userID int64) func(key string) bool {
	marks := h.scheduler.MarksFor(ctx, userID)
	own := map[string]bool{}
	for _, w := range h.ownWords(ctx, userID) {
		own[w.ItemKey()] = true
	}
	return func(key string) bool {
		if marks[key] == domain.MarkKnown {
			return false
		}
		if own[key] {
			return true
		}
		_, ok := h.catalog.FindWord(key)
		return ok
	}
}

// lessonCheckPool lists what a check of lesson can ask: the lesson's words
// askable allows, its sentences when there are enough of them for wrong
// options, and its grammar points and word-order questions.
func (h *Handler) lessonCheckPool(c domain.Course, lesson int, askable func(key string) bool) domain.LessonCheckPool {
	var pool domain.LessonCheckPool
	for _, key := range c.CourseKeys(lesson, true) {
		if askable(key) {
			pool.Words = append(pool.Words, key)
		}
	}
	if sentences := c.Sentences(lesson, true); len(sentences) >= lessonMinSentences {
		for _, s := range sentences {
			pool.Sentences = append(pool.Sentences, s.ItemKey())
		}
	}
	for _, g := range h.catalog.CourseGrammar(c, lesson, true) {
		pool.Grammar = append(pool.Grammar, g.ItemKey())
	}
	for _, o := range h.catalog.CourseOrders(c, lesson, true) {
		pool.Orders = append(pool.Orders, o.ItemKey())
	}
	return pool
}

// checkWordDirection asks a word the way its shape calls for, as the
// textbook's word drill does: kanji ask their reading, and kana-only words and
// false friends ask their meaning.
func (h *Handler) checkWordDirection(ctx context.Context, userID int64, key string) domain.WordDirection {
	if w, ok := h.findWord(ctx, userID, key); ok && w.HasKanji() && !w.IsFalseFriend() {
		return domain.WordKanjiReading
	}
	return domain.WordReadingMeaning
}

// handleLessonCheckQuiz serves the next unanswered question of a check. The
// check's questions follow from its start, and an answer given since then
// marks a question done, so the server keeps no round state.
func (h *Handler) handleLessonCheckQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if !h.coursesEnabled(w, r) {
		return
	}
	check, ok := parseLessonCheck(r.URL.Query(), time.Now())
	if !ok {
		renderError(w, r, http.StatusBadRequest, "invalid lesson check")
		return
	}
	c, found, err := h.courses.Course(r.Context(), userID, check.course)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course for a lesson check", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "course not found")
		return
	}
	items := h.lessonCheckPool(c, check.lesson, h.checkableWords(r.Context(), userID)).Pick(check.seed(userID))
	answers, err := h.scheduler.AnswersSince(r.Context(), userID, check.since)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load answers for a lesson check", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	answered := make(map[domain.LessonCheckItem]bool, len(answers))
	for _, a := range answers {
		answered[domain.LessonCheckItem{Kind: a.ItemKind, ItemKey: a.ItemKey}] = true
	}
	for _, it := range items {
		if answered[it] {
			continue
		}
		item := practice.DueItem{Kind: it.Kind, ItemKey: it.ItemKey}
		if it.Kind == domain.ItemVocab {
			item.Direction = string(h.checkWordDirection(r.Context(), userID, it.ItemKey))
		}
		h.renderItemQuestion(w, r, userID, item, lessonCheckHref(check.course, check.lesson, check.since), false)
		return
	}
	// Every question is answered, or the lesson has too little to ask: the
	// client ends the round on this state.
	h.renderDueUnavailable(w, r)
}

// lessonCheckResult scores the check a summary POST names and keeps a
// finished one's best result. ok is false when the POST names no check.
func (h *Handler) lessonCheckResult(r *http.Request, userID int64) (*lessonCheckResultView, bool) {
	if h.courses == nil || r.PostFormValue("kind") != "checkpoint" {
		return nil, false
	}
	now := time.Now()
	check, ok := parseLessonCheck(r.PostForm, now)
	if !ok {
		return nil, false
	}
	ctx := r.Context()
	c, found, err := h.courses.Course(ctx, userID, check.course)
	if err != nil || !found {
		if err != nil {
			slog.ErrorContext(ctx, "failed to load course for a lesson check result", "error", err)
		}
		return nil, false
	}
	items := h.lessonCheckPool(c, check.lesson, h.checkableWords(ctx, userID)).Pick(check.seed(userID))
	answers, err := h.scheduler.AnswersSince(ctx, userID, check.since)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load answers for a lesson check result", "error", err)
		return nil, false
	}
	correct, answered := domain.LessonCheckScore(items, answers)
	v := &lessonCheckResultView{
		Course: check.course, Lesson: check.lesson,
		Correct: correct, Total: len(items),
		Finished: len(items) > 0 && answered == len(items),
	}
	v.Passed = v.Finished && domain.LessonCheckPasses(correct, len(items))
	if v.Finished && h.lessonChecks != nil {
		if _, err := h.lessonChecks.SaveLessonCheck(ctx, userID, domain.LessonCheck{CourseID: check.course, Lesson: check.lesson, Correct: correct, Total: len(items)}, now); err != nil {
			slog.ErrorContext(ctx, "failed to save a lesson check", "error", err)
		}
	}
	if v.Passed {
		v.Next = h.nextAfterLesson(ctx, userID, c, check.lesson)
	}
	return v, true
}

// nextAfterLesson is the lesson after lesson of c when the learner is at it,
// and nil otherwise, so passing a check of an earlier lesson never moves the
// learner back.
func (h *Handler) nextAfterLesson(ctx context.Context, userID int64, c domain.Course, lesson int) *nextLessonView {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for the next lesson", "error", err)
		return nil
	}
	for _, s := range domain.GroupSeries(courses) {
		cur := s.Current()
		if cur.ID != c.ID || cur.Reached().Number != lesson {
			continue
		}
		next, l, ok := s.Next()
		if !ok {
			return nil
		}
		_, volume := domain.SeriesOf(next)
		return &nextLessonView{Course: next.ID, Lesson: l.Number, Title: l.Title, Volume: volume}
	}
	return nil
}

// lessonChecksFor reads userID's check results for course; a failed read shows
// none rather than failing the page.
func (h *Handler) lessonChecksFor(ctx context.Context, userID, course int64) map[int]domain.LessonCheck {
	if h.lessonChecks == nil {
		return nil
	}
	checks, err := h.lessonChecks.LessonChecks(ctx, userID, course)
	if err != nil {
		slog.WarnContext(ctx, "failed to load lesson checks", "error", err)
		return nil
	}
	return checks
}

// lessonCheckFor is lesson's check on a page; nil when checks are off.
func (h *Handler) lessonCheckFor(c domain.Course, lesson int, askable func(key string) bool, checks map[int]domain.LessonCheck) *lessonCheckView {
	if h.lessonChecks == nil {
		return nil
	}
	best := checks[lesson]
	return &lessonCheckView{
		Ready:   len(h.lessonCheckPool(c, lesson, askable).Pick(0)) > 0,
		Correct: best.Correct,
		Total:   best.Total,
		Passed:  best.Passed(),
	}
}
