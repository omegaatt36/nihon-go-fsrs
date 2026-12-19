package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// drill is the server side of one practice drill. It owns the drill's
// content: the routes, the review queue and the review page reach it by kind
// and pass only item keys. Kinds missing from drills still go through the
// per-kind switches; docs/upstream.md moves them here one at a time.
type drill struct {
	kind  domain.ItemKind
	title string
	// enabled reports whether this server can serve the drill and, when it
	// cannot, renders the reason.
	enabled func(h *Handler, w http.ResponseWriter, r *http.Request) bool
	// quiz serves GET /ui/quiz?kind=<kind>.
	quiz func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64)
	// answer scores POST /ui/answer; queue sends the learner back to the review queue.
	answer func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, queue bool)
	// askable returns which item keys the learner can be asked now. Content
	// that lives in the learner's own rows is loaded once per call; built-in
	// content is indexed once at startup.
	askable func(h *Handler, ctx context.Context, userID int64) func(key string) bool
	// ask renders the question for one item, linking on to nextHref.
	ask func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, key, nextHref string, queue bool)
	// retryHref links the review page to a question about one item; typed
	// asks for typed input where the drill offers it.
	retryHref func(key string, typed bool) string
}

var drills = map[domain.ItemKind]drill{
	domain.ItemCloze:    clozeDrill,
	domain.ItemSentence: sentenceDrill,
}

// drillFor returns the registered drill for a kind, as sent by a client.
func drillFor(kind string) (drill, bool) {
	d, ok := drills[domain.ItemKind(kind)]
	return d, ok
}

var clozeDrill = drill{
	kind:  domain.ItemCloze,
	title: "例句",
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		if h.clozeQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
			return false
		}
		return true
	},
	quiz:   (*Handler).handleClozeQuiz,
	answer: (*Handler).handleClozeAnswer,
	askable: func(h *Handler, _ context.Context, _ int64) func(string) bool {
		return func(key string) bool {
			_, ok := h.clozeKeys[key]
			return ok
		}
	},
	ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, key, nextHref string, queue bool) {
		if h.clozeQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
			return
		}
		cq := h.clozeQuiz.Generate(domain.SetAllWords, practice.FocusClozePicker(key))
		input := InputChoice
		if h.loadDrillInputs(r, userID).Cloze == InputType {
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
	},
	retryHref: func(key string, typed bool) string {
		href := "/ui/quiz?kind=cloze&set=all&focus=" + url.QueryEscape(key)
		if typed {
			href += "&input=type"
		}
		return href
	},
}

var sentenceDrill = drill{
	kind:  domain.ItemSentence,
	title: "課本句子",
	enabled: func(h *Handler, w http.ResponseWriter, r *http.Request) bool {
		return h.coursesEnabled(w, r)
	},
	quiz:   (*Handler).handleSentenceQuiz,
	answer: (*Handler).handleSentenceAnswer,
	askable: func(h *Handler, ctx context.Context, userID int64) func(string) bool {
		keys := h.sentenceKeys(ctx, userID)
		return func(key string) bool {
			_, ok := keys[key]
			return ok
		}
	},
	ask: func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, key, nextHref string, queue bool) {
		sentences, err := h.loadLearnerSentences(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load course sentences for the due queue", "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		h.renderSentenceQuestion(w, r, sentences, sentences.all(), practice.FocusSentencePicker(key), nextHref, queue)
	},
	retryHref: func(key string, _ bool) string {
		return "/ui/quiz?kind=sentence&focus=" + url.QueryEscape(key)
	},
}

func keySet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		set[key] = struct{}{}
	}
	return set
}
