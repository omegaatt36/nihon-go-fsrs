package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// sentenceQuizView asks for the Japanese sentence that says a textbook
// translation or, in domain.SentenceListening, for what a played sentence means.
type sentenceQuizView struct {
	Direction string
	Prompt    string
	Answer    string
	Options   []string
	ItemKey   string
	Lesson    int
	NextHref  string
	// PromptAudio marks a listening question: Audio is its clip when there is
	// one, and Speech the text to synthesize otherwise.
	PromptAudio bool
	Speech      string
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	sentencePreview
}

// sentencePreview shows a textbook sentence the learner has never answered,
// in the sentence or the word-order drill, before it is asked: First is set,
// and Ruby comes only with it.
type sentencePreview struct {
	First bool
	// Ruby is the sentence with dictionary readings over its kanji words.
	Ruby []domain.RubySegment
	// Audio is the sentence's clip, sent with First or a listening question.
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
	Direction string
	Correct   bool
	Picked    string
	Answer    string
	// AnswerRuby is the sentence with dictionary readings over its kanji
	// words: Answer, or the Prompt of a listening question.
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

// sentenceNextHref names direction only when a round asks for more than
// translations.
func sentenceNextHref(direction string, scope courseScope, scoped bool) string {
	href := "/ui/quiz?kind=sentence"
	if direction == domain.SentenceMixed {
		href += "&direction=" + direction
	}
	return href + scopeQuery(scope, scoped)
}

// listeningShare is how many questions of a mixed round hold one listening
// question on average, so new sentences keep coming in from their translation.
const listeningShare = 3

// sentenceAsk is one direction a sentence question can be asked in.
type sentenceAsk struct {
	direction string
	pick      practice.PickFunc[domain.CourseSentence]
}

// sentenceAsks returns the directions to try for the next question, in order.
// A mixed round tries both, so it goes on while either has something to ask.
func (h *Handler) sentenceAsks(ctx context.Context, userID int64, direction string, now time.Time) []sentenceAsk {
	compose := sentenceAsk{domain.SentenceCompose, h.scheduler.SentencePicker(ctx, userID, now)}
	if direction != domain.SentenceMixed {
		return []sentenceAsk{compose}
	}
	listen := sentenceAsk{domain.SentenceListening, h.scheduler.ListeningPicker(ctx, userID, now)}
	if rand.IntN(listeningShare) == 0 {
		return []sentenceAsk{listen, compose}
	}
	return []sentenceAsk{compose, listen}
}

// focusSentence asks for one sentence in the direction of its card.
func focusSentence(key, direction string) []sentenceAsk {
	if direction != domain.SentenceListening {
		direction = domain.SentenceCompose
	}
	return []sentenceAsk{{direction, practice.Focus[domain.CourseSentence](key)}}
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

	direction := query.Get("direction")
	var asks []sentenceAsk
	if focus := query.Get("focus"); focus != "" {
		asks = focusSentence(focus, direction)
		if !scoped {
			pool = sentences.all()
		}
	} else {
		asks = h.sentenceAsks(r.Context(), userID, direction, time.Now())
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no sentences to practise")
		return
	}
	h.renderSentenceQuestion(w, r, userID, sentences, pool, asks, sentenceNextHref(direction, scope, scoped), false)
}

// nextSentence returns the first question the asks find in pool, and its
// direction; ok is false when none does.
func nextSentence(sentences learnerSentences, pool []domain.CourseSentence, asks []sentenceAsk) (q practice.SentenceQuestion, direction string, ok bool, err error) {
	for _, ask := range asks {
		i, err := ask.pick(pool)
		if err != nil {
			return practice.SentenceQuestion{}, "", false, fmt.Errorf("pick a %s sentence: %w", ask.direction, err)
		}
		if i < 0 || i >= len(pool) {
			continue
		}
		generate := practice.GenerateSentence
		if ask.direction == domain.SentenceListening {
			generate = practice.GenerateListening
		}
		if q, ok = generate(pool[i], sentences.course(pool[i].Course)); ok {
			return q, ask.direction, true, nil
		}
	}
	return practice.SentenceQuestion{}, "", false, nil
}

func (h *Handler) renderSentenceQuestion(w http.ResponseWriter, r *http.Request, userID int64, sentences learnerSentences, pool []domain.CourseSentence, asks []sentenceAsk, nextHref string, fromDueQueue bool) {
	q, direction, ok, err := nextSentence(sentences, pool, asks)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		if fromDueQueue {
			h.renderDueUnavailable(w, r)
		} else {
			h.renderPlanUnavailable(w, r, userID)
		}
		return
	}
	view := sentenceQuizView{
		Direction:    direction,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		ItemKey:      q.Sentence.ItemKey(),
		Lesson:       q.Sentence.Lesson,
		NextHref:     nextHref,
		FromDueQueue: fromDueQueue,
	}
	if direction == domain.SentenceListening {
		view.PromptAudio = true
		view.Speech = q.Sentence.Target
		view.Audio = h.catalog.ExampleAudio(q.Sentence.Target)
	} else {
		view.sentencePreview = h.previewSentence(r.Context(), userID, q.Sentence, fromDueQueue)
	}
	if err := h.render(w, r, "sentence_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render sentence quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// handleSentenceAnswer scores the picked option against the learner's own course.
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
	direction, prompt, answer := domain.SentenceCompose, s.Meaning, s.Target
	if r.PostFormValue("direction") == domain.SentenceListening {
		direction, prompt, answer = domain.SentenceListening, s.Target, s.Meaning
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == answer

	if !h.recordAnswer(w, r, userID, domain.ItemSentence, direction, s.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	// The frontend keeps the question's NextHref for the round; this one only ends a lone answer.
	nextHref := sentenceNextHref("", courseScope{}, false)
	if fromDueQueue {
		nextHref = dueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "sentence_result", isCorrect, sentenceAnswerView{
		Direction:  direction,
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     answer,
		AnswerRuby: h.sentenceRuby(r.Context(), s.Target),
		Prompt:     prompt,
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
		h.renderSentenceQuestion(w, r, userID, sentences, sentences.all(), focusSentence(due.ItemKey, due.Direction), nextHref, queue)
	},
	retryHref: func(key, direction string, _ bool) string {
		href := "/ui/quiz?kind=sentence&focus=" + url.QueryEscape(key)
		if direction == domain.SentenceListening {
			href += "&direction=" + direction
		}
		return href
	},
	againHref: func(r *http.Request) string {
		scope, scoped := parseCourseScope(r.PostForm)
		return sentenceNextHref(r.PostFormValue("direction"), scope, scoped)
	},
}
