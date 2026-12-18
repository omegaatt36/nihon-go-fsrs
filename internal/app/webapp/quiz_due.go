package webapp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// dueNextHref carries no per-question state; NextDue re-evaluates what is overdue at
// request time. A queue question must return this href or the run becomes single-drill,
// and it must repeat the learner's "only" filter or the next question ignores it.
func dueNextHref(only ...domain.ItemKind) string {
	params := url.Values{"kind": {"due"}}
	for _, kind := range only {
		params.Add("only", string(kind))
	}
	return "/ui/quiz?" + params.Encode()
}

// parseOnly reads the "only" drill filter; ok is false when a value names no drill.
func parseOnly(values []string) (kinds []domain.ItemKind, ok bool) {
	for _, value := range values {
		kind, valid := parseKind(value)
		if !valid {
			return nil, false
		}
		kinds = append(kinds, kind)
	}
	return kinds, true
}

// handleDueQuiz serves one mixed-queue question through the drill NextDue picks, reusing
// that drill's own generate-and-render path. Each branch ignores set and links back here.
func (h *Handler) handleDueQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	values := r.URL.Query()["skip"]
	if len(values) > 100 {
		renderError(w, r, http.StatusBadRequest, "too many skipped items")
		return
	}
	excluded := make([]practice.DueItem, 0, len(values))
	for _, value := range values {
		var parts []string
		if err := json.Unmarshal([]byte(value), &parts); err != nil || len(parts) != 3 {
			renderError(w, r, http.StatusBadRequest, "invalid skipped item")
			return
		}
		excluded = append(excluded, practice.DueItem{Kind: domain.ItemKind(parts[0]), Direction: parts[1], ItemKey: parts[2]})
	}
	// "only" restricts the queue to the drills the learner chose to review; absent means all.
	only, ok := parseOnly(r.URL.Query()["only"])
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown drill")
		return
	}
	resolves := h.itemResolver(r.Context(), userID, only)
	due, ok := h.scheduler.NextDueWhere(r.Context(), userID, time.Now(), resolves, excluded...)
	if !ok {
		h.renderDueUnavailable(w, r)
		return
	}

	h.renderItemQuestion(w, r, userID, due, dueNextHref(only...), true)
}

// itemResolver reports whether an item can be asked now, from the drills in
// only when it names any. Course sentences live in the learner's own rows, so
// they resolve per request, and textbook words the word list lacks are the
// learner's own vocabulary items.
func (h *Handler) itemResolver(ctx context.Context, userID int64, only []domain.ItemKind) func(practice.DueItem) bool {
	var sentenceKeys, grammarKeys, orderKeys, ownKeys map[string]struct{}
	return func(d practice.DueItem) bool {
		if len(only) > 0 && !slices.Contains(only, d.Kind) {
			return false
		}
		if d.Kind == domain.ItemSentence {
			if sentenceKeys == nil {
				sentenceKeys = h.sentenceKeys(ctx, userID)
			}
			_, ok := sentenceKeys[d.ItemKey]
			return ok
		}
		if d.Kind == domain.ItemOrder {
			if orderKeys == nil {
				orderKeys = h.orderKeys(ctx, userID)
			}
			_, ok := orderKeys[d.ItemKey]
			return ok
		}
		if d.Kind == domain.ItemGrammar {
			if grammarKeys == nil {
				grammarKeys = h.grammarKeys(ctx, userID)
			}
			_, ok := grammarKeys[d.ItemKey]
			return ok
		}
		if d.Kind == domain.ItemVocab && !h.dueResolves(d) {
			if ownKeys == nil {
				ownKeys = map[string]struct{}{}
				for _, w := range h.ownWords(ctx, userID) {
					ownKeys[w.ItemKey()] = struct{}{}
				}
			}
			_, ok := ownKeys[d.ItemKey]
			return ok
		}
		return h.dueResolves(d)
	}
}

// renderItemQuestion asks the one item due names through its drill's own
// question view, linking on to nextHref. queue marks a review-queue question,
// whose answer goes back to the queue; an item that cannot be asked renders
// the queue's "nothing due" state.
func (h *Handler) renderItemQuestion(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
	inputs := h.loadDrillInputs(r, userID)
	switch due.Kind {
	case domain.ItemKana:
		mode, direction := domain.ParseKanaProgressDirection(due.Direction)
		q := h.quiz.Generate(mode, direction, domain.SetAll, practice.FocusPicker(due.ItemKey))
		tmpl := "quiz"
		if inputs.Kana == InputType && q.Direction != domain.DirectionWriting {
			tmpl = "type_kana"
		}
		if err := h.render(w, r, tmpl, quizView{
			Mode:         q.Mode,
			Direction:    q.Direction,
			Set:          q.Set,
			Prompt:       q.Prompt,
			Answer:       q.Answer,
			Options:      q.Options,
			Romaji:       q.Romaji,
			Glyph:        q.Glyph,
			Hiragana:     q.Hiragana,
			Audio:        q.Audio,
			PromptAudio:  kanaPromptAudio(q.Direction),
			NextHref:     nextHref,
			FromDueQueue: queue,
		}); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (kana)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemVocab:
		if h.wordQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "vocabulary quiz not configured")
			return
		}
		direction := domain.WordDirection(due.Direction).Default()
		wq, ok := h.learnerWordQuiz(r, userID).GenerateFiltered(direction, domain.SetAllWords, h.scheduler.VocabFilter(r.Context(), userID), practice.FocusWordPicker(due.ItemKey))
		if !ok {
			// The focused word is known-marked or the pool shrank below
			// four — degrade to the queue's nothing-due state.
			h.renderDueUnavailable(w, r)
			return
		}
		tmpl := "vocab_quiz"
		if inputs.typed(domain.ItemVocab, string(wq.Direction)) {
			tmpl = "type_vocab"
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
		}); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (vocab)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemVerb:
		if h.verbQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "verb quiz not configured")
			return
		}
		form := domain.VerbForm(due.Direction).Default()
		vq := h.verbQuiz.Generate(form, domain.SetAllWords, practice.FocusWordPicker(due.ItemKey))
		if err := h.render(w, r, "verb_quiz", verbQuizView{
			Form:         vq.Form,
			Set:          vq.Set,
			Prompt:       vq.Prompt,
			Answer:       vq.Answer,
			Options:      vq.Options,
			Word:         vq.Word,
			Class:        vq.Class,
			Accepted:     []string{vq.Answer},
			NextHref:     nextHref,
			FromDueQueue: queue,
		}); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (verb)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemAdjective:
		if h.adjectiveQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "adjective quiz not configured")
			return
		}
		form := domain.AdjForm(due.Direction).Default()
		aq := h.adjectiveQuiz.Generate(form, domain.SetAllWords, practice.FocusWordPicker(due.ItemKey))
		if err := h.render(w, r, "adjective_quiz", adjectiveQuestionView(aq, nextHref, queue)); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (adjective)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemParticle:
		if h.particleQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "particle quiz not configured")
			return
		}
		pq := h.particleQuiz.Generate(domain.SetAllWords, practice.FocusParticlePicker(due.ItemKey))
		if err := h.render(w, r, "particle_quiz", particleQuizView{
			Set:          pq.Set,
			Prompt:       pq.Prompt,
			Answer:       pq.Answer,
			Options:      pq.Options,
			Sentence:     pq.Sentence,
			Word:         pq.Word,
			Accepted:     []string{pq.Answer},
			NextHref:     nextHref,
			FromDueQueue: queue,
		}); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (particle)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemCounter:
		cq, ok := practice.GenerateCounter(domain.CounterAllGroups, practice.FocusCounterPicker(due.ItemKey))
		if !ok {
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		if err := h.render(w, r, "counter_quiz", counterQuestionView(cq, domain.CounterAllGroups, nextHref, queue)); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (counter)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemKanji:
		if h.kanjiQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "kanji quiz not configured")
			return
		}
		kq, ok := h.kanjiQuiz.Generate(domain.KanjiDirection(due.Direction), domain.SetAllWords, practice.FocusKanjiPicker(due.ItemKey))
		if !ok {
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		if err := h.render(w, r, "kanji_quiz", kanjiQuestionView(kq, nextHref, queue)); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (kanji)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemCloze:
		if h.clozeQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
			return
		}
		cq := h.clozeQuiz.Generate(domain.SetAllWords, practice.FocusClozePicker(due.ItemKey))
		input := InputChoice
		if inputs.Cloze == InputType {
			input = InputType
		}
		if err := h.render(w, r, "cloze_quiz", clozeQuizView{
			Set:          cq.Set,
			Input:        input,
			Prompt:       cq.Prompt,
			Answer:       cq.Answer,
			Options:      cq.Options,
			Sentence:     cq.Sentence,
			Word:         cq.Word,
			Accepted:     cq.Accepted,
			NextHref:     nextHref,
			FromDueQueue: queue,
		}); err != nil {
			slog.ErrorContext(r.Context(), "failed to render due quiz (cloze)", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		}

	case domain.ItemSentence:
		sentences, err := h.loadLearnerSentences(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course sentences for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderSentenceQuestion(w, r, sentences, sentences.all(), practice.FocusSentencePicker(due.ItemKey), nextHref, queue)

	case domain.ItemGrammar:
		sentences, err := h.loadLearnerGrammar(r, userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course grammar for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderGrammarQuestion(w, r, sentences.grammarAll(), practice.FocusGrammarPicker(due.ItemKey), nextHref, queue)

	case domain.ItemOrder:
		sentences, err := h.loadLearnerSentences(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course word-order sentences for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderOrderQuestion(w, r, sentences.ordersAll(), practice.FocusOrderPicker(due.ItemKey), nextHref, queue)

	default:
		// NextDue only returns kinds RecordAnswer wrote, so this branch is unreachable today.
		// Degrading to "nothing due" is safer than a 500 if a future kind misses the switch.
		slog.ErrorContext(r.Context(), "NextDue returned an unrecognized item kind", "kind", due.Kind)
		h.renderDueUnavailable(w, r)
	}
}

// Renders the queue's "nothing due" state; NextDue collapses every cause into ok=false.
func (h *Handler) renderDueUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := h.render(w, r, "due_unavailable", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due-unavailable", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
