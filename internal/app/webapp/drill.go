package webapp

import (
	"context"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// drill is the server side of one practice drill. It owns the drill's
// content: the routes, the review queue and the review page reach it by kind
// and pass only item keys and progress directions. A kind with no drill, such
// as shadowing, is never asked as a question.
type drill struct {
	kind study.ItemKind
	// title names the drill in Mandarin on every screen that lists drills;
	// titleEN names it in the Live coach's English study log.
	title   string
	titleEN string
	// enabled reports whether this server can serve the drill and, when it
	// cannot, renders the reason.
	enabled func(h *Handler, w http.ResponseWriter, r *http.Request) bool
	// quiz serves GET /ui/quiz?kind=<kind>.
	quiz func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64)
	// answer scores POST /ui/answer; queue sends the learner back to the review queue.
	answer func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, queue bool)
	// askable returns which due items the learner can be asked now. Content
	// that lives in the learner's own rows is loaded once per call; built-in
	// content is indexed once at startup.
	askable func(h *Handler, ctx context.Context, userID int64) func(practice.DueItem) bool
	// ask renders the question for one due item in its progress direction,
	// linking on to nextHref.
	ask func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool)
	// retryHref links the review page to a question about one item in the
	// direction the learner misses most; typed asks for typed input where the
	// drill offers it.
	retryHref func(key, direction string, typed bool) string
}

var drills = map[study.ItemKind]drill{
	domain.ItemKana:      kanaDrill,
	domain.ItemVocab:     vocabDrill,
	domain.ItemVerb:      verbDrill,
	domain.ItemAdjective: adjectiveDrill,
	domain.ItemParticle:  particleDrill,
	domain.ItemCloze:     clozeDrill,
	domain.ItemSentence:  sentenceDrill,
	domain.ItemGrammar:   grammarDrill,
	domain.ItemOrder:     orderDrill,
	domain.ItemCounter:   counterDrill,
	domain.ItemKanji:     kanjiDrill,
}

// drillFor returns the registered drill for a kind, as sent by a client.
func drillFor(kind string) (drill, bool) {
	d, ok := drills[study.ItemKind(kind)]
	return d, ok
}

func keySet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		set[key] = struct{}{}
	}
	return set
}
