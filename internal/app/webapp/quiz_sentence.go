package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// sentenceQuizView asks for the Japanese sentence that says a textbook translation.
type sentenceQuizView struct {
	Direction string
	Prompt    string
	Answer    string
	Options   []string
	ItemKey   string
	Lesson    int
	NextHref  string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	sentencePreview
}

// sentencePreview shows a textbook sentence the learner has never answered,
// in the sentence or the word-order drill, before it is asked: First is set,
// and Ruby and Audio come only with it.
type sentencePreview struct {
	First bool
	// Ruby is the sentence with dictionary readings over its kanji words.
	Ruby  []domain.RubySegment
	Audio string
}

// previewSentence returns the preview of s when the learner has never
// answered it in either drill. A saved correction is the learner's own
// sentence, so it needs none.
func (h *Handler) previewSentence(ctx context.Context, userID int64, s domain.CourseSentence, fromDueQueue bool) sentencePreview {
	if fromDueQueue || s.Wrong != "" ||
		!h.neverAnswered(ctx, userID, domain.ItemSentence, s.ItemKey()) ||
		!h.neverAnswered(ctx, userID, domain.ItemOrder, s.ItemKey()) {
		return sentencePreview{}
	}
	return sentencePreview{First: true, Ruby: h.sentenceRuby(ctx, s.Target), Audio: h.catalog.ExampleAudio(s.Target)}
}

type sentenceAnswerView struct {
	Correct bool
	Picked  string
	Answer  string
	// AnswerRuby is Answer with dictionary readings over its kanji words.
	AnswerRuby []domain.RubySegment
	Prompt     string
	// Audio is the recorded clip when present; Speech is the fallback text to synthesize.
	Audio    string
	Speech   string
	NextHref string
}

// learnerSentences holds every translated example sentence of a learner's
// courses, grouped by course, with the lesson each course has reached, and
// the corrections they saved.
type learnerSentences struct {
	courses     []domain.Course
	corrections []domain.CourseSentence
	catalog     *domain.Catalog
	// locale picks the language of the textbook-free grammar points; it only
	// matters to handlers that show or score a question.
	locale string
}

func (h *Handler) loadLearnerSentences(ctx context.Context, userID int64) (learnerSentences, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerSentences{}, err
	}
	l := learnerSentences{courses: courses, catalog: h.catalog}
	if h.corrections != nil {
		saved, err := h.corrections.Corrections(ctx, userID)
		if err != nil {
			return learnerSentences{}, err
		}
		for _, c := range saved {
			l.corrections = append(l.corrections, c.Sentence())
		}
	}
	return l, nil
}

// reached returns the sentences of every course up to the lesson it has
// reached, then the saved corrections.
func (l learnerSentences) reached() []domain.CourseSentence {
	var out []domain.CourseSentence
	for _, c := range l.courses {
		out = append(out, c.Sentences(c.CurrentLesson, false)...)
	}
	return append(out, l.corrections...)
}

// all returns every sentence of every course, reached or not, then the saved
// corrections.
func (l learnerSentences) all() []domain.CourseSentence {
	return append(l.textbook(), l.corrections...)
}

func (l learnerSentences) textbook() []domain.CourseSentence {
	var out []domain.CourseSentence
	for _, c := range l.courses {
		out = append(out, c.Sentences(maxLesson(c), false)...)
	}
	return out
}

// course returns all sentences of the course with the given ID. A correction
// belongs to course 0 and may meet any sentence as a distractor.
func (l learnerSentences) course(id int64) []domain.CourseSentence {
	if id == 0 {
		return append(slices.Clone(l.corrections), l.textbook()...)
	}
	for _, c := range l.courses {
		if c.ID == id {
			return c.Sentences(maxLesson(c), false)
		}
	}
	return nil
}

// find returns the sentence with the given progress key.
func (l learnerSentences) find(key string) (domain.CourseSentence, bool) {
	for _, s := range l.all() {
		if s.ItemKey() == key {
			return s, true
		}
	}
	return domain.CourseSentence{}, false
}

func maxLesson(c domain.Course) int {
	n := 0
	for _, l := range c.Lessons {
		n = max(n, l.Number)
	}
	return n
}

// sentenceKeys returns the progress keys of every sentence a learner can be asked.
func (h *Handler) sentenceKeys(ctx context.Context, userID int64) (map[string]struct{}, error) {
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load course sentences: %w", err)
	}
	keys := map[string]struct{}{}
	for _, s := range sentences.all() {
		keys[s.ItemKey()] = struct{}{}
	}
	return keys, nil
}

func sentenceNextHref(scope courseScope, scoped bool) string {
	return "/ui/quiz?kind=sentence" + scopeQuery(scope, scoped)
}

// handleSentenceQuiz serves a sentence question from one course's lessons when
// the URL names a course, otherwise from every course up to its current lesson.
func (h *Handler) handleSentenceQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	if !h.coursesEnabled(w, r) {
		return
	}
	sentences, err := h.loadLearnerSentences(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course sentences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	query := r.URL.Query()
	scope, scoped := parseCourseScope(query)
	var pool []domain.CourseSentence
	if scoped {
		found := false
		for _, c := range sentences.courses {
			if c.ID == scope.Course {
				pool, found = c.Sentences(scope.Lesson, scope.Only), true
			}
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
	} else {
		pool = sentences.reached()
	}

	pick := h.scheduler.SentencePicker(r.Context(), userID, time.Now())
	if focus := query.Get("focus"); focus != "" {
		pick = practice.Focus[domain.CourseSentence](focus)
		if !scoped {
			pool = sentences.all()
		}
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no sentences to practise")
		return
	}
	h.renderSentenceQuestion(w, r, userID, sentences, pool, pick, sentenceNextHref(scope, scoped), false)
}

func (h *Handler) renderSentenceQuestion(w http.ResponseWriter, r *http.Request, userID int64, sentences learnerSentences, pool []domain.CourseSentence, pick practice.PickFunc[domain.CourseSentence], nextHref string, fromDueQueue bool) {
	i, err := pick(pool)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	ok := i >= 0 && i < len(pool)
	var q practice.SentenceQuestion
	if ok {
		q, ok = practice.GenerateSentence(pool[i], sentences.course(pool[i].Course))
	}
	if !ok {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r)
		}
		return
	}
	if err := h.render(w, r, "sentence_quiz", sentenceQuizView{
		Direction:       domain.SentenceCompose,
		Prompt:          q.Prompt,
		Answer:          q.Answer,
		Options:         q.Options,
		ItemKey:         q.Sentence.ItemKey(),
		Lesson:          q.Sentence.Lesson,
		NextHref:        nextHref,
		FromDueQueue:    fromDueQueue,
		sentencePreview: h.previewSentence(r.Context(), userID, q.Sentence, fromDueQueue),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render sentence quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// handleSentenceAnswer scores the picked sentence against the learner's own course.
func (h *Handler) handleSentenceAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !h.coursesEnabled(w, r) {
		return
	}
	sentences, err := h.loadLearnerSentences(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load course sentences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	s, ok := sentences.find(r.PostFormValue("key"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == s.Target

	if !h.recordAnswer(w, r, userID, domain.ItemSentence, domain.SentenceCompose, s.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
	nextHref := sentenceNextHref(courseScope{}, false)
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "sentence_result", isCorrect, sentenceAnswerView{
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     s.Target,
		AnswerRuby: h.sentenceRuby(r.Context(), s.Target),
		Prompt:     s.Meaning,
		Audio:      h.catalog.ExampleAudio(s.Target),
		Speech:     s.Target,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render sentence result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

var sentenceDrill = drill{
	kind:    domain.ItemSentence,
	title:   "課本句子",
	titleEN: "Textbook Sentences",
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		return h.coursesEnabled(w, r)
	},
	available: func(h *Handler) bool { return h.courses != nil },
	coverage:  (*Handler).sentenceProgress,
	quiz:      (*Handler).handleSentenceQuiz,
	answer:    (*Handler).handleSentenceAnswer,
	askable: func(h *Handler, ctx context.Context, userID int64) askableFunc {
		return askableIn(h.sentenceKeys(ctx, userID))
	},
	ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
		sentences, err := h.loadLearnerSentences(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course sentences for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderSentenceQuestion(w, r, userID, sentences, sentences.all(), practice.Focus[domain.CourseSentence](due.ItemKey), nextHref, queue)
	},
	retryHref: func(key, _ string, _ bool) string {
		return "/ui/quiz?kind=sentence&focus=" + url.QueryEscape(key)
	},
	againHref: func(r *http.Request) string {
		scope, scoped := parseCourseScope(r.PostForm)
		return sentenceNextHref(scope, scoped)
	},
}
