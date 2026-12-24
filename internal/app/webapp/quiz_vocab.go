package webapp

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type vocabQuizView struct {
	Direction domain.WordDirection
	Set       domain.WordSet
	Prompt    string
	Answer    string
	Options   []string
	Word      domain.Word
	// Every string the answer handler treats as correct, including the word's
	// alternate spellings where they exist.
	Accepted []string
	NextHref string
	// See practice.WordQuestion.
	Affixes  domain.KanaAffixes
	StemOnly bool
	// Authorizes the pre-answer audio button; see promptAudioAllowed.
	PromptAudio bool
	// FromDueQueue — see quizView.FromDueQueue.
	FromDueQueue bool
	// First is set when the learner has never answered the word in any
	// direction, so the app shows the word before it asks.
	First bool
	// Recall is set when a well-known reading is typed although the learner
	// answers this drill by choice; see recallTyped.
	Recall bool
}

// The pre-answer clip pronounces the word, so it leaks the answer unless the prompt is the
// pronunciation itself. Listening is the exception: there the clip is the whole prompt.
func promptAudioAllowed(d domain.WordDirection) bool {
	return d == domain.WordReadingMeaning || d.Listening()
}

func (d vocabDrill) serve(h *Handler, w http.ResponseWriter, r *http.Request, userID int64) {
	if !d.enabled(h, w, r) {
		return
	}
	mode := domain.WordDirection(r.URL.Query().Get("direction")).DefaultMode()
	set := domain.WordSet(r.URL.Query().Get("set"))
	if !set.Valid() {
		set = domain.SetAllWords
	}
	input := InputMode(r.URL.Query().Get("input"))

	now := time.Now()
	focus := r.URL.Query().Get("focus")
	pickFor := func(d domain.WordDirection) practice.PickFunc[domain.Word] {
		if focus != "" {
			return practice.Focus[domain.Word](focus)
		}
		return h.scheduler.WordPicker(r.Context(), userID, d, now)
	}
	filter := h.scheduler.VocabFilter(r.Context(), userID)
	scope, scoped := parseCourseScope(r.URL.Query())
	if scoped {
		courseFilter, found, err := h.courseFilter(r, userID, scope, filter)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course for the vocab quiz", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		if !found {
			renderError(w, r, http.StatusNotFound, "course not found")
			return
		}
		filter, set = courseFilter, domain.SetAllWords
	}
	poolSet := set
	var learnNext map[string]bool
	if focus == "" {
		learnNext = h.nextWords(r.Context(), userID, now)
	}
	if len(learnNext) > 0 {
		poolSet, filter = domain.SetAllWords, addNextWords(set, filter, learnNext)
	}
	var wq practice.WordQuestion
	var ok bool
	var err error
	if mode.ByShape() {
		wq, ok, err = d.learnerQuiz(h, r, userID).GenerateByShape(mode, poolSet, filter, learnNext, pickFor)
	} else {
		wq, ok, err = d.learnerQuiz(h, r, userID).GeneratePlanned(mode, poolSet, filter, pickFor(mode))
	}
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to pick the next question", err)
		return
	}
	if !ok {
		// Nothing eligible: either today's new-item slots are spent, or known
		// marks emptied the pool. Never a random pick over excluded words.
		h.renderNothingToAsk(w, r, userID, now, h.renderVocabUnavailable)
		return
	}

	tmpl, recall := "vocab_quiz", false
	if input == InputType && vocabTypeSupported(wq.Direction) {
		tmpl = "type_vocab"
	} else if h.recallTyped(r.Context(), userID, wq.Direction, wq.Word.ItemKey()) {
		tmpl, recall = "type_vocab", true
	}
	if err := h.render(w, r, tmpl, vocabQuizView{
		Direction:   wq.Direction,
		Set:         set,
		Prompt:      wq.Prompt,
		Answer:      wq.Answer,
		Options:     wq.Options,
		Word:        wq.Word,
		Accepted:    wq.Accepted,
		NextHref:    vocabNextHref(mode, set, input) + scopeQuery(scope, scoped),
		Affixes:     wq.Affixes,
		StemOnly:    wq.StemOnly,
		PromptAudio: promptAudioAllowed(wq.Direction),
		First:       h.neverAnswered(r.Context(), userID, domain.ItemVocab, wq.Word.ItemKey()),
		Recall:      recall,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render vocab quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// nextWords returns the item keys of the words the learner asked to learn next,
// has not answered yet and can start now: once today's new-item slots are
// spent, only those already given one. A failed read leaves them out of this
// question.
func (h *Handler) nextWords(ctx context.Context, userID int64, now time.Time) map[string]bool {
	next := map[string]bool{}
	for key, mark := range h.scheduler.MarksFor(ctx, userID) {
		if mark == domain.MarkNext {
			next[key] = true
		}
	}
	if len(next) == 0 {
		return nil
	}
	answered, err := h.scheduler.RetrievabilityFor(ctx, userID, domain.ItemVocab, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load answered words; asking without the words to learn next", "error", err)
		return nil
	}
	maps.DeleteFunc(next, func(key string, _ bool) bool {
		_, ok := answered[key]
		return ok
	})
	plan, _, err := h.scheduler.DailyPlan(ctx, userID, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load the daily plan; asking without the words to learn next", "error", err)
		return nil
	}
	if !plan.Spent() {
		return next
	}
	introduced, err := h.scheduler.IntroducedKeys(ctx, userID, domain.ItemVocab)
	if err != nil {
		slog.WarnContext(ctx, "failed to load introduced words; asking without the words to learn next", "error", err)
		return nil
	}
	maps.DeleteFunc(next, func(key string, _ bool) bool {
		_, ok := introduced[key]
		return !ok
	})
	return next
}

// addNextWords narrows a pool of every word to set and filter, then adds the
// words of next, so a word met while reading is taught even when the round is
// about another level or a textbook lesson.
func addNextWords(set domain.WordSet, filter practice.WordFilter, next map[string]bool) practice.WordFilter {
	return func(pool []domain.Word) []domain.Word {
		kept := make([]domain.Word, 0, len(pool))
		var asked []domain.Word
		for _, w := range pool {
			switch {
			case next[w.ItemKey()]:
				asked = append(asked, w)
			case set.Matches(w.Level):
				kept = append(kept, w)
			}
		}
		if filter != nil {
			kept = filter(kept)
		}
		return append(kept, asked...)
	}
}

// neverAnswered reports whether the learner has no progress on the item in
// any direction. A failed read counts as answered, so the question is asked
// as usual.
func (h *Handler) neverAnswered(ctx context.Context, userID int64, kind study.ItemKind, key string) bool {
	rows, err := h.scheduler.ItemProgress(ctx, userID, kind, key)
	if err != nil {
		slog.WarnContext(ctx, "item progress read failed; asking without the word first", "kind", kind, "error", err)
		return false
	}
	return len(rows) == 0
}

// renderVocabUnavailable shows the vocab drill's "nothing to select" state:
// every word in the requested pool is known-marked (or the pool is otherwise
// empty), so no question can be built without resurrecting excluded words.
func (h *Handler) renderVocabUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := h.render(w, r, "vocab_unavailable", nil); err != nil {
		slog.Error("failed to render vocab-unavailable", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// scopeQuery is the course scope's URL suffix, or nothing outside a course.
func scopeQuery(scope courseScope, scoped bool) string {
	if !scoped {
		return ""
	}
	return scope.query()
}

// vocabNextHref links to another question in mode, a direction or
// domain.WordByShape. It keeps input=type only when the mode takes typed answers.
func vocabNextHref(mode domain.WordDirection, set domain.WordSet, input InputMode) string {
	s := "/ui/quiz?kind=vocab&direction=" + string(mode) + "&set=" + string(set)
	if input == InputType && (mode == domain.WordByShape || vocabTypeSupported(mode)) {
		s += "&input=type"
	}
	return s
}

type vocabAnswerView struct {
	Direction domain.WordDirection
	Set       domain.WordSet
	Input     InputMode
	Correct   bool
	Picked    string
	Word      domain.Word
	// AnswerRuby is the correct answer split with its reading, set only when
	// the answer is written in kanji, such as the meaning → word direction.
	AnswerRuby []domain.RubySegment
	NextHref   string
}

// answer scores the picked answer against the catalog word the form names.
func (d vocabDrill) answer(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if !d.enabled(h, w, r) {
		return
	}
	set := domain.WordSet(r.PostFormValue("set"))
	input := InputMode(r.PostFormValue("input"))
	q, ok := d.learnerQuiz(h, r, userID).Answer(r.PostFormValue("key"), domain.WordDirection(r.PostFormValue("direction")), r.PostFormValue("stem") == "1")
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	picked := r.PostFormValue("picked")
	isCorrect := scoreAccepted(picked, q.Accepted)

	if !h.recordAnswer(w, r, userID, domain.ItemVocab, string(q.Direction), q.Word.ItemKey(), isCorrect, historyInput(input)) {
		return
	}
	if !isCorrect {
		h.noteMistake(r, userID, domain.ItemVocab, string(q.Direction), q.Word.ItemKey(), q.Answer)
	}

	nextHref := vocabNextHref(q.Direction, set, input)
	if fromDueQueue {
		nextHref = dueNextHref()
	}

	if err := h.renderAnswer(w, r, userID, "vocab_result", isCorrect, vocabAnswerView{
		Direction:  q.Direction,
		Set:        set,
		Input:      input,
		Correct:    isCorrect,
		Picked:     picked,
		Word:       q.Word,
		AnswerRuby: headwordRuby(q.Answer, q.Word),
		NextHref:   nextHref,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render vocab result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// learnerQuiz is the drill's quiz, in the request's language, over the word
// list and the learner's own textbook words.
func (d vocabDrill) learnerQuiz(h *Handler, r *http.Request, userID int64) *practice.WordQuiz {
	return d.quiz.With(h.ownWords(r.Context(), userID)).InEnglish(requestLocale(r) == "en")
}

// scoreAccepted reports whether picked matches any accepted spelling.
func scoreAccepted(picked string, accepted []string) bool {
	normPicked := normalizeAnswer(picked)
	for _, entry := range accepted {
		if normalizeAnswer(entry) == normPicked {
			return true
		}
	}
	return false
}

// vocabDrill is the vocabulary drill over the loaded catalog.
type vocabDrill struct {
	quizContent[practice.WordQuiz]
}

func newVocabDrill(quiz *practice.WordQuiz) drill {
	d := vocabDrill{newQuizContent("vocabulary", quiz, func() []string { return quiz.PoolKeys(domain.SetAllWords) })}
	return drill{
		kind:       domain.ItemVocab,
		title:      "單字",
		titleEN:    "Vocabulary",
		typable:    func(direction string) bool { return vocabTypeSupported(domain.WordDirection(direction)) },
		label:      wordKeyLabel,
		wordDetail: true,
		enabled:    d.enabled,
		available:  d.available,
		coverage: func(h *Handler, ctx context.Context, userID int64) (progressView, bool) {
			return h.poolProgress(ctx, userID, domain.ItemVocab, d.keys), true
		},
		quiz:    d.serve,
		answer:  d.answer,
		askable: d.askable,
		ask:     d.ask,
		retryHref: func(key, direction string, typed bool) string {
			href := "/ui/quiz?kind=vocab&direction=" + url.QueryEscape(string(domain.WordDirection(direction).Default())) + "&set=all&focus=" + url.QueryEscape(key)
			if typed {
				href += "&input=type"
			}
			return href
		},
		againHref: func(r *http.Request) string {
			mode := domain.WordDirection(r.PostFormValue("direction")).DefaultMode()
			set := domain.WordSet(r.PostFormValue("set"))
			input := InputMode(r.PostFormValue("input"))
			scope, scoped := parseCourseScope(r.PostForm)
			return vocabNextHref(mode, set, input) + scopeQuery(scope, scoped)
		},
	}
}

// askable admits the built-in words and the words of the learner's own
// courses, which are loaded only when a key is not built in.
func (d vocabDrill) askable(h *Handler, ctx context.Context, userID int64) askableFunc {
	var own map[string]struct{}
	return func(due practice.DueItem) (bool, error) {
		if _, ok := d.known[due.ItemKey]; ok {
			return true, nil
		}
		if own == nil {
			words, err := h.loadOwnWords(ctx, userID)
			if err != nil {
				return false, err
			}
			own = make(map[string]struct{}, len(words))
			for _, w := range words {
				own[w.ItemKey()] = struct{}{}
			}
		}
		_, ok := own[due.ItemKey]
		return ok, nil
	}
}

func (d vocabDrill) ask(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
	if !d.enabled(h, w, r) {
		return
	}
	direction := domain.WordDirection(due.Direction).Default()
	wq, ok := d.learnerQuiz(h, r, userID).GenerateFiltered(direction, domain.SetAllWords, h.scheduler.VocabFilter(r.Context(), userID), practice.Focus[domain.Word](due.ItemKey))
	if !ok {
		// The focused word is known-marked or the pool shrank below
		// four — degrade to the queue's nothing-due state.
		h.renderDueUnavailable(w, r)
		return
	}
	tmpl, recall := "vocab_quiz", false
	if h.loadDrillInputs(r, userID).typed(domain.ItemVocab, string(wq.Direction)) {
		tmpl = "type_vocab"
	} else if h.recallTyped(r.Context(), userID, wq.Direction, wq.Word.ItemKey()) {
		tmpl, recall = "type_vocab", true
	}
	if err := h.render(w, r, tmpl, vocabQuizView{
		Direction:    wq.Direction,
		Set:          wq.Set,
		Prompt:       wq.Prompt,
		Answer:       wq.Answer,
		Options:      wq.Options,
		Word:         wq.Word,
		Accepted:     wq.Accepted,
		NextHref:     nextHref,
		Affixes:      wq.Affixes,
		StemOnly:     wq.StemOnly,
		PromptAudio:  promptAudioAllowed(wq.Direction),
		FromDueQueue: queue,
		Recall:       recall,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due quiz (vocab)", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
