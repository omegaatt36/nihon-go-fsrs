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

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type lessonCheckView struct {
	Ready   bool
	Correct int
	Total   int
	Passed  bool
}

type lessonCheckResultView struct {
	Course   int64
	Lesson   int
	Correct  int
	Total    int
	Passed   bool
	Finished bool
	Next     *nextLessonView `json:",omitempty"`
}

func lessonCheckHref(course int64, lesson int, since time.Time) string {
	params := url.Values{"kind": {"checkpoint"}, "course": {strconv.FormatInt(course, 10)}, "lesson": {strconv.Itoa(lesson)}}
	setRoundStart(params, since)
	return "/ui/quiz?" + params.Encode()
}

type lessonCheckRequest struct {
	course int64
	lesson int
	since  time.Time
}

func parseLessonCheck(v url.Values, now time.Time) (lessonCheckRequest, bool) {
	course, err := strconv.ParseInt(v.Get("course"), 10, 64)
	if err != nil || course <= 0 {
		return lessonCheckRequest{}, false
	}
	lesson, err := strconv.Atoi(v.Get("lesson"))
	if err != nil || lesson < 1 {
		return lessonCheckRequest{}, false
	}
	return lessonCheckRequest{course: course, lesson: lesson, since: parseRoundStart(v, now)}, true
}

func (c lessonCheckRequest) seed(userID int64) uint64 {
	h := fnv.New64a()
	for _, n := range []int64{userID, c.course, int64(c.lesson), c.since.Unix()} {
		_ = binary.Write(h, binary.LittleEndian, n)
	}
	return h.Sum64()
}

func (h *Handler) checkableWords(ctx context.Context, userID int64) func(key string) bool {
	d, offered := h.drill(h.words.Kind)
	if !offered {
		return func(string) bool { return false }
	}
	marks, askable := h.scheduler.MarksFor(ctx, userID), d.Askable(ctx, userID)
	unreadable := false
	return func(key string) bool {
		if unreadable || marks[key] == study.MarkKnown {
			return false
		}
		ok, err := askable(practice.DueItem{Kind: h.words.Kind, ItemKey: key})
		if err != nil {
			slog.WarnContext(ctx, "failed to load the words a lesson check can ask", "error", err)
			unreadable = true
		}
		return ok && !unreadable
	}
}

const (
	lessonCheckSentences = 2
	lessonCheckGrammar   = 1
	lessonCheckOrders    = 1
)

func (h *Handler) pickLessonCheck(seed uint64, c course.Course, lesson int, askable func(key string) bool) []learner.LessonCheckItem {
	sentences := learner.LessonCheckPart{Kind: drill.KindSentence, Most: lessonCheckSentences}
	if all := c.Sentences(lesson, true); len(all) >= lessonMinSentences {
		for _, s := range all {
			sentences.Keys = append(sentences.Keys, s.ItemKey())
		}
	}
	grammar := learner.LessonCheckPart{Kind: domain.ItemGrammar, Most: lessonCheckGrammar}
	for _, g := range h.catalog.CourseGrammar(c, lesson, true) {
		grammar.Keys = append(grammar.Keys, g.ItemKey())
	}
	orders := learner.LessonCheckPart{Kind: domain.ItemOrder, Most: lessonCheckOrders}
	for _, o := range h.catalog.CourseOrders(c, lesson, true) {
		orders.Keys = append(orders.Keys, o.ItemKey())
	}
	words := learner.LessonCheckPart{Kind: h.words.Kind, Most: learner.LessonCheckSize}
	for _, key := range c.Keys(lesson, true, h.words.Key) {
		if askable(key) {
			words.Keys = append(words.Keys, key)
		}
	}
	return learner.PickLessonCheck(seed, sentences, grammar, orders, words)
}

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
	picked := h.pickLessonCheck(check.seed(userID), c, check.lesson, h.checkableWords(r.Context(), userID))
	items := make([]practice.DueItem, len(picked))
	for i, it := range picked {
		items[i] = practice.DueItem{Kind: it.Kind, ItemKey: it.ItemKey}
	}
	h.askNextUnanswered(w, r, userID, items, check.since, len(items), lessonCheckHref(check.course, check.lesson, check.since), func(item practice.DueItem) practice.DueItem {
		if d := h.drills[item.Kind]; d.CheckAs != nil {
			item.Direction = d.CheckAs(r.Context(), userID, item.ItemKey)
		}
		return item
	})
}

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
	items := h.pickLessonCheck(check.seed(userID), c, check.lesson, h.checkableWords(ctx, userID))
	answers, err := h.scheduler.AnswersSince(ctx, userID, check.since)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load answers for a lesson check result", "error", err)
		return nil, false
	}
	correct, answered := learner.LessonCheckScore(items, answers)
	v := &lessonCheckResultView{
		Course: check.course, Lesson: check.lesson,
		Correct: correct, Total: len(items),
		Finished: len(items) > 0 && answered == len(items),
	}
	v.Passed = v.Finished && learner.LessonCheckPasses(correct, len(items))
	if v.Finished && h.lessonChecks != nil {
		if _, err := h.lessonChecks.SaveLessonCheck(ctx, userID, learner.LessonCheck{CourseID: check.course, Lesson: check.lesson, Correct: correct, Total: len(items)}, now); err != nil {
			slog.ErrorContext(ctx, "failed to save a lesson check", "error", err)
		}
	}
	if v.Passed {
		v.Next = h.nextAfterLesson(ctx, userID, c, check.lesson)
	}
	return v, true
}

func (h *Handler) nextAfterLesson(ctx context.Context, userID int64, c course.Course, lesson int) *nextLessonView {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for the next lesson", "error", err)
		return nil
	}
	for _, s := range course.GroupSeries(courses) {
		cur := s.Current()
		if cur.ID != c.ID || cur.Reached().Number != lesson {
			continue
		}
		next, l, ok := s.Next()
		if !ok {
			return nil
		}
		_, volume := course.SeriesOf(next)
		return &nextLessonView{Course: next.ID, Lesson: l.Number, Title: l.Title, Volume: volume}
	}
	return nil
}

func (h *Handler) lessonChecksFor(ctx context.Context, userID, course int64) map[int]learner.LessonCheck {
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

func (h *Handler) lessonCheckFor(c course.Course, lesson int, askable func(key string) bool, checks map[int]learner.LessonCheck) *lessonCheckView {
	if h.lessonChecks == nil {
		return nil
	}
	best := checks[lesson]
	return &lessonCheckView{
		Ready:   len(h.pickLessonCheck(0, c, lesson, askable)) > 0,
		Correct: best.Correct,
		Total:   best.Total,
		Passed:  best.Passed(),
	}
}
