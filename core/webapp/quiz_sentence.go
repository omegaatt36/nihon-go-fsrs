package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

type sentenceQuizView struct {
	Direction    string
	Prompt       string
	Answer       string
	Options      []string
	ItemKey      string
	Lesson       int
	NextHref     string
	PromptAudio  bool
	Speech       string
	FromDueQueue bool
	webpart.SentencePreview
}

func (h *Handler) previewSentence(ctx context.Context, userID int64, s course.Sentence, at webpart.Asking) webpart.SentencePreview {
	met := func(kind study.ItemKind) bool { return !h.scheduler.NeverAnswered(ctx, userID, kind, s.ItemKey()) }
	if !at.Teach || s.Wrong != "" || slices.ContainsFunc(h.sentenceKinds, met) {
		return webpart.SentencePreview{}
	}
	return webpart.SentencePreview{First: true, Ruby: h.sentenceRuby(ctx, s.Target), Audio: h.textbook.LineAudio(s.Target)}
}

type sentenceAnswerView struct {
	Direction  string
	Correct    bool
	Picked     string
	Answer     string
	AnswerRuby []language.RubySegment
	Prompt     string
	Audio      string
	Speech     string
	NextHref   string
}

type learnerSentences struct {
	courses     []course.Course
	corrections []course.Sentence
}

func (h *Handler) loadLearnerSentences(ctx context.Context, userID int64) (learnerSentences, error) {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return learnerSentences{}, err
	}
	l := learnerSentences{courses: courses}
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

func (l learnerSentences) reached() []course.Sentence {
	var out []course.Sentence
	for _, c := range l.courses {
		out = append(out, c.Sentences(c.CurrentLesson, false)...)
	}
	return append(out, l.corrections...)
}

func (l learnerSentences) all() []course.Sentence {
	return append(l.textbook(), l.corrections...)
}

func (l learnerSentences) textbook() []course.Sentence {
	var out []course.Sentence
	for _, c := range l.courses {
		out = append(out, c.Sentences(c.LastLesson(), false)...)
	}
	return out
}

func (l learnerSentences) course(id int64) []course.Sentence {
	if id == 0 {
		return append(slices.Clone(l.corrections), l.textbook()...)
	}
	for _, c := range l.courses {
		if c.ID == id {
			return c.Sentences(c.LastLesson(), false)
		}
	}
	return nil
}

func (l learnerSentences) find(key string) (course.Sentence, bool) {
	for _, s := range l.all() {
		if s.ItemKey() == key {
			return s, true
		}
	}
	return course.Sentence{}, false
}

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

func sentenceNextHref(direction string, scope webpart.CourseScope) string {
	return "/ui/quiz?kind=sentence" + mixedQuery(direction) + scope.Query()
}

func sentenceAsks(ctx context.Context, scheduler *practice.Scheduler, userID int64, direction string, now time.Time) []drillAsk[course.Sentence] {
	return roundAsks(direction,
		drillAsk[course.Sentence]{drill.SentenceCompose, drill.SentencePicker(ctx, scheduler, userID, now)},
		drillAsk[course.Sentence]{drill.SentenceListening, drill.SentenceListeningPicker(ctx, scheduler, userID, now)})
}

func focusSentence(key, direction string) []drillAsk[course.Sentence] {
	if direction != drill.SentenceListening {
		direction = drill.SentenceCompose
	}
	return []drillAsk[course.Sentence]{{direction, drill.Focus[course.Sentence](key)}}
}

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
	scope, scoped := webpart.ParseCourseScope(query)
	var pool []course.Sentence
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

	direction, now := query.Get("direction"), time.Now()
	var asks []drillAsk[course.Sentence]
	if focus := query.Get("focus"); focus != "" {
		asks = focusSentence(focus, direction)
		if !scoped {
			pool = sentences.all()
		}
	} else if scope.Plan {
		asks = append(
			sentenceAsks(r.Context(), h.scheduler.From(study.BucketExtra), userID, direction, now),
			sentenceAsks(r.Context(), h.scheduler.From(study.BucketDue), userID, direction, now)...,
		)
	} else {
		asks = sentenceAsks(r.Context(), h.scheduler, userID, direction, now)
	}
	if len(pool) == 0 {
		renderError(w, r, http.StatusNotFound, "no sentences to practise")
		return
	}
	h.renderSentenceQuestion(w, r, userID, sentences, pool, asks, sentenceNextHref(direction, scope), webpart.Asking{Teach: true})
}

func (h *Handler) renderSentenceQuestion(w http.ResponseWriter, r *http.Request, userID int64, sentences learnerSentences, pool []course.Sentence, asks []drillAsk[course.Sentence], nextHref string, at webpart.Asking) {
	q, direction, ok, err := nextQuestion(pool, asks, func(s course.Sentence, direction string) (drill.SentenceQuestion, bool) {
		if direction == drill.SentenceListening {
			return drill.GenerateSentenceListening(s, sentences.course(s.Course))
		}
		return drill.GenerateSentence(s, sentences.course(s.Course))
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
	view := sentenceQuizView{
		Direction:    direction,
		Prompt:       q.Prompt,
		Answer:       q.Answer,
		Options:      q.Options,
		ItemKey:      q.Sentence.ItemKey(),
		Lesson:       q.Sentence.Lesson,
		NextHref:     nextHref,
		FromDueQueue: at.Queue,
	}
	if direction == drill.SentenceListening {
		view.PromptAudio = true
		view.Speech = q.Sentence.Target
		view.Audio = h.textbook.LineAudio(q.Sentence.Target)
	} else {
		view.SentencePreview = h.previewSentence(r.Context(), userID, q.Sentence, at)
	}
	if err := h.render(w, r, "sentence_quiz", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render sentence quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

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
	direction, prompt, answer := drill.SentenceCompose, s.Meaning, s.Target
	if r.PostFormValue("direction") == drill.SentenceListening {
		direction, prompt, answer = drill.SentenceListening, s.Target, s.Meaning
	}
	picked := r.PostFormValue("picked")
	isCorrect := picked == answer

	if !h.recordAnswer(w, r, userID, drill.KindSentence, direction, s.ItemKey(), isCorrect, study.InputChoice) {
		return
	}

	nextHref := sentenceNextHref("", webpart.CourseScope{})
	if fromDueQueue {
		nextHref = webpart.DueNextHref()
	}
	if err := h.renderAnswer(w, r, userID, "sentence_result", isCorrect, sentenceAnswerView{
		Direction:  direction,
		Correct:    isCorrect,
		Picked:     picked,
		Answer:     answer,
		AnswerRuby: h.sentenceRuby(r.Context(), s.Target),
		Prompt:     prompt,
		Audio:      h.textbook.LineAudio(s.Target),
		Speech:     s.Target,
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render sentence result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) sentenceDrill() webpart.Drill {
	return webpart.Drill{
		Kind:      drill.KindSentence,
		Title:     "課本句子",
		TitleEN:   "Textbook Sentences",
		Enabled:   h.coursesEnabled,
		Available: func() bool { return h.courses != nil },
		Coverage:  h.sentenceProgress,
		Quiz:      h.handleSentenceQuiz,
		Answer:    h.handleSentenceAnswer,
		CheckAs:   func(context.Context, int64, string) string { return drill.SentenceCompose },
		Askable: func(ctx context.Context, userID int64) webpart.AskableFunc {
			return webpart.AskableIn(h.sentenceKeys(ctx, userID))
		},
		Ask: func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
			sentences, err := h.loadLearnerSentences(r.Context(), userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load course sentences for the due queue", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			h.renderSentenceQuestion(w, r, userID, sentences, sentences.all(), focusSentence(due.ItemKey, due.Direction), nextHref, webpart.Asking{Queue: queue})
		},
		RetryHref: func(key, direction string, _ bool) string {
			href := "/ui/quiz?kind=sentence&focus=" + url.QueryEscape(key)
			if direction == drill.SentenceListening {
				href += "&direction=" + direction
			}
			return href
		},
		AgainHref: func(r *http.Request) string {
			scope, _ := webpart.ParseCourseScope(r.PostForm)
			return sentenceNextHref(r.PostFormValue("direction"), scope)
		},
		OfSentences: true,
	}
}
