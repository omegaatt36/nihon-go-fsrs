package webapp

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type quizView struct {
	Mode      domain.Mode
	Direction domain.Direction
	Set       domain.KanaSet
	Prompt    string
	Answer    string
	Options   []string
	// Canonical regardless of direction, so the result can show them.
	Romaji string
	Glyph  string
	// Canonical item identity; the stored direction also distinguishes the script.
	Hiragana string
	// Audio and PromptAudio drive the listening direction's pre-answer clip.
	Audio       string
	PromptAudio bool
	NextHref    string
	// Round-tripped with the answer so handleAnswer can send the learner
	// back to the queue instead of rebuilding this drill's next URL.
	FromDueQueue bool
}

func (h *Handler) handleQuiz(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.URL.Query().Get("kind") {
	case "vocab":
		h.handleVocabQuiz(w, r, userID)
		return
	case "verb":
		h.handleVerbQuiz(w, r, userID)
		return
	case "adjective":
		h.handleAdjectiveQuiz(w, r, userID)
		return
	case "particle":
		h.handleParticleQuiz(w, r, userID)
		return
	case "cloze":
		h.handleClozeQuiz(w, r, userID)
		return
	case "sentence":
		h.handleSentenceQuiz(w, r, userID)
		return
	case "grammar":
		h.handleGrammarQuiz(w, r, userID)
		return
	case "order":
		h.handleOrderQuiz(w, r, userID)
		return
	case "counter":
		h.handleCounterQuiz(w, r, userID)
		return
	case "kanji":
		h.handleKanjiQuiz(w, r, userID)
		return
	case "due":
		h.handleDueQuiz(w, r, userID)
		return
	case "checkpoint":
		h.handleLessonCheckQuiz(w, r, userID)
		return
	case "mistakes":
		h.handleMistakesQuiz(w, r, userID)
		return
	}
	mode := domain.Mode(r.URL.Query().Get("mode"))
	direction := domain.Direction(r.URL.Query().Get("direction"))
	if !direction.Valid() {
		// Resolve before Generate runs so the picker scopes progress lookups to the same bucket.
		direction = domain.DirectionForward
	}
	set := domain.KanaSet(r.URL.Query().Get("set"))
	// Resolve before the picker so it reads the progress bucket the answer is recorded in.
	mode = set.PracticeMode(mode)
	input := InputMode(r.URL.Query().Get("input"))

	pick := h.scheduler.KanaPicker(r.Context(), userID, direction, time.Now(), mode)
	if focus := r.URL.Query().Get("focus"); focus != "" {
		// /ui/review retry links target one missed item.
		pick = practice.FocusPicker(focus)
	}
	q, ok := h.quiz.GeneratePlanned(mode, direction, set, pick)
	if !ok {
		h.renderPlanUnavailable(w, r)
		return
	}

	if q.Direction == domain.DirectionWriting {
		// A drawing is the answer; there is no typed form of it.
		input = InputChoice
	}
	tmpl := "quiz"
	if input == InputType {
		tmpl = "type_kana"
	}

	if err := h.render(w, r, tmpl, quizView{
		Mode:        q.Mode,
		Direction:   q.Direction,
		Set:         q.Set,
		Prompt:      q.Prompt,
		Answer:      q.Answer,
		Options:     q.Options,
		Romaji:      q.Romaji,
		Glyph:       q.Glyph,
		Hiragana:    q.Hiragana,
		Audio:       q.Audio,
		PromptAudio: kanaPromptAudio(q.Direction),
		NextHref:    kanaNextHref(q.Mode, q.Direction, q.Set, input),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render quiz", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// kanaPromptAudio reports whether the question may play the kana's clip before
// the answer: the listening prompt is the clip, and the writing prompt is the
// romaji the clip only repeats. The other prompts would give the answer away.
func kanaPromptAudio(d domain.Direction) bool {
	return d == domain.DirectionListening || d == domain.DirectionWriting
}

// Forwards input=type only when the current phase was typed, keeping the next question typed.
func kanaNextHref(mode domain.Mode, direction domain.Direction, set domain.KanaSet, input InputMode) string {
	s := "/ui/quiz?mode=" + string(mode) + "&direction=" + string(direction) + "&set=" + string(set)
	if input == InputType {
		s += "&input=type"
	}
	return s
}

type answerView struct {
	Mode      domain.Mode
	Direction domain.Direction
	Set       domain.KanaSet
	Input     InputMode
	Correct   bool
	Romaji    string
	Glyph     string
	Picked    string
	NextHref  string
	// Identifies missed items for the client-side session summary.
	// retry list without deriving it from Glyph, which follows Mode.
	ItemKey string
	// Keyed off ItemKey, the hiragana spelling the audio table indexes. Empty renders
	// the speechSynthesis button instead.
	Audio string
}

func (h *Handler) handleAnswer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}

	fromDueQueue := r.PostFormValue("due") != ""

	switch r.PostFormValue("kind") {
	case "vocab":
		h.handleVocabAnswer(w, r, userID, fromDueQueue)
	case "verb":
		h.handleVerbAnswer(w, r, userID, fromDueQueue)
	case "adjective":
		h.handleAdjectiveAnswer(w, r, userID, fromDueQueue)
	case "particle":
		h.handleParticleAnswer(w, r, userID, fromDueQueue)
	case "cloze":
		h.handleClozeAnswer(w, r, userID, fromDueQueue)
	case "sentence":
		h.handleSentenceAnswer(w, r, userID, fromDueQueue)
	case "grammar":
		h.handleGrammarAnswer(w, r, userID, fromDueQueue)
	case "order":
		h.handleOrderAnswer(w, r, userID, fromDueQueue)
	case "counter":
		h.handleCounterAnswer(w, r, userID, fromDueQueue)
	case "kanji":
		h.handleKanjiAnswer(w, r, userID, fromDueQueue)
	case "kana":
		h.handleKanaAnswer(w, r, userID, fromDueQueue)
	default:
		renderError(w, r, http.StatusBadRequest, "unknown kind")
	}
}

// handleKanaAnswer scores the answer against the kana table entry the form names.
func (h *Handler) handleKanaAnswer(w http.ResponseWriter, r *http.Request, userID int64, fromDueQueue bool) {
	if h.quiz == nil {
		renderError(w, r, http.StatusNotImplemented, "kana quiz not configured")
		return
	}
	set := domain.KanaSet(r.PostFormValue("set"))
	if !set.Valid() {
		set = domain.SetAll
	}
	q, ok := h.quiz.Answer(r.PostFormValue("key"), domain.Mode(r.PostFormValue("mode")), domain.Direction(r.PostFormValue("direction")))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown item")
		return
	}
	mode, direction := q.Mode, q.Direction
	picked := r.PostFormValue("picked")
	input := InputMode(r.PostFormValue("input"))
	isCorrect := normalizeAnswer(picked) == normalizeAnswer(q.Answer)

	if !h.recordAnswer(w, r, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), q.Hiragana, isCorrect, historyInput(input)) {
		return
	}

	nextHref := kanaNextHref(mode, direction, set, input)
	if fromDueQueue {
		nextHref = dueNextHref()
	}

	if err := h.renderAnswer(w, r, userID, "result", isCorrect, answerView{
		Mode:      mode,
		Direction: direction,
		Set:       set,
		Input:     input,
		Correct:   isCorrect,
		Romaji:    q.Romaji,
		Glyph:     q.Glyph,
		Picked:    picked,
		NextHref:  nextHref,
		ItemKey:   q.Hiragana,
		Audio:     q.Audio,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render result", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
