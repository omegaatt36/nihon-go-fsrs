package webapp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// askableFunc reports whether the learner can be asked a due item now. An
// error means the drill's content could not be read, not that the item is gone.
type askableFunc func(practice.DueItem) (bool, error)

// askableIn allows the items whose key is in keys, or fails with the error met
// while loading them.
func askableIn(keys map[string]struct{}, err error) askableFunc {
	return func(d practice.DueItem) (bool, error) {
		_, ok := keys[d.ItemKey]
		return ok, err
	}
}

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
	// available reports whether this server can serve the drill, for the
	// pages that list drills.
	available func(h *Handler) bool
	// coverage is how much of the drill the learner has learned, for the home
	// page; false leaves the drill off it.
	coverage func(h *Handler, ctx context.Context, userID int64) (progressView, bool)
	// quiz serves GET /ui/quiz?kind=<kind>.
	quiz func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64)
	// answer scores POST /ui/answer; queue sends the learner back to the review queue.
	answer func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, queue bool)
	// askable returns which due items the learner can be asked now. Content
	// that lives in the learner's own rows is loaded once per call; built-in
	// content is indexed once at startup.
	askable func(h *Handler, ctx context.Context, userID int64) askableFunc
	// ask renders the question for one due item in its progress direction,
	// linking on to nextHref.
	ask func(h *Handler, w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool)
	// retryHref links the review page to a question about one item in the
	// direction the learner misses most; typed asks for typed input where the
	// drill offers it.
	retryHref func(key, direction string, typed bool) string
	// againHref starts another round from a round summary, with the settings
	// the last answered question carried.
	againHref func(r *http.Request) string
	// typable reports whether the drill may ask for a typed answer in a
	// progress direction once the learner's saved settings choose typing for
	// it; nil keeps the drill to choices.
	typable func(direction string) bool
	// label renders an item key on the review page, the mistakes notebook and
	// round summaries; nil shows the key as it is.
	label func(h *Handler, key string) string
	// wordDetail links the drill's items to the word detail page: the drills
	// that practise catalog words.
	wordDetail bool
}

// builtinDrills are the drills this package ships, filled in init because the
// drills' own handlers read them back, for the learner's saved answer modes,
// and a package-level initializer would make that a cycle. An app adds its own
// through Params.ChoiceDrills; Handler.drills holds both.
var builtinDrills map[study.ItemKind]drill

func init() {
	builtinDrills = map[study.ItemKind]drill{
		domain.ItemKana:       kanaDrill,
		domain.ItemVocab:      vocabDrill,
		domain.ItemVerb:       verbDrill,
		domain.ItemAdjective:  adjectiveDrill,
		domain.ItemParticle:   particleDrill,
		domain.ItemCloze:      clozeDrill,
		domain.ItemSentence:   sentenceDrill,
		domain.ItemGrammar:    grammarDrill,
		domain.ItemOrder:      orderDrill,
		domain.ItemCounter:    counterDrill,
		domain.ItemKanji:      kanjiDrill,
		domain.ItemLessonWord: lessonWordDrill,
	}
	for kind, d := range builtinDrills {
		uiLabels[string(kind)] = d.title
	}
}

// drill returns the drill for a kind when this server offers it.
func (h *Handler) drill(kind study.ItemKind) (drill, bool) {
	if !slices.Contains(h.drillKinds, kind) {
		return drill{}, false
	}
	return h.drills[kind], true
}

// drillFor returns the drill for a kind as a client sent it.
func (h *Handler) drillFor(kind string) (drill, bool) {
	return h.drill(study.ItemKind(kind))
}

// defaultDrill serves a request whose kind names no drill this server offers.
func (h *Handler) defaultDrill() drill {
	return h.drills[h.drillKinds[0]]
}

// offeredDrillView is one drill as the browser learns of it at startup. The
// rest comes with a drill the app brought; the browser has the built-in
// drills' texts itself.
type offeredDrillView struct {
	Kind    study.ItemKind
	Title   string `json:",omitempty"`
	TitleEN string `json:",omitempty"`
	Hint    string `json:",omitempty"`
	HintEN  string `json:",omitempty"`
	Badge   string `json:",omitempty"`
	// ListenHint, ListenHintEN and Typed: see practice.ChoiceDrill.
	ListenHint   string `json:",omitempty"`
	ListenHintEN string `json:",omitempty"`
	Typed        bool   `json:",omitempty"`
}

func keySet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		set[key] = struct{}{}
	}
	return set
}

// reservedKinds name something else where a drill's kind goes: the shadowing
// cards, and the quiz rounds that mix drills.
var reservedKinds = []study.ItemKind{domain.ItemShadow, "due", "checkpoint", "mistakes"}

// drillOffer is the drills a server offers.
type drillOffer struct {
	// kinds are in listing order, the drills the app brought last.
	kinds []study.ItemKind
	// drills also holds the built-in drills outside kinds, which old progress
	// and saved corrections can still name.
	drills map[study.ItemKind]drill
	views  []offeredDrillView
}

// newDrillOffer offers the built-in drills in kinds and then the ones the app
// brought. It rejects an offer it cannot serve: no drills, an unknown kind, a
// kind listed twice or an incomplete drill.
func newDrillOffer(kinds []study.ItemKind, brought []practice.ChoiceDrill) (drillOffer, error) {
	o := drillOffer{drills: maps.Clone(builtinDrills)}
	for _, kind := range kinds {
		if _, ok := o.drills[kind]; !ok {
			return drillOffer{}, fmt.Errorf("drill %q is not registered", kind)
		}
		if slices.Contains(o.kinds, kind) {
			return drillOffer{}, fmt.Errorf("drill %q is listed twice", kind)
		}
		o.kinds = append(o.kinds, kind)
		o.views = append(o.views, offeredDrillView{Kind: kind})
	}
	for _, d := range brought {
		if err := d.Validate(); err != nil {
			return drillOffer{}, err
		}
		if _, taken := o.drills[d.Kind]; taken || slices.Contains(reservedKinds, d.Kind) {
			return drillOffer{}, fmt.Errorf("choice drill kind %q is already taken", d.Kind)
		}
		o.drills[d.Kind] = choiceDrill(d)
		o.kinds = append(o.kinds, d.Kind)
		o.views = append(o.views, offeredDrillView{
			Kind: d.Kind, Title: d.Title, TitleEN: d.TitleEN, Hint: d.Hint, HintEN: d.HintEN, Badge: d.Badge,
			ListenHint: d.ListenHint, ListenHintEN: d.ListenHintEN, Typed: d.Typed,
		})
	}
	if len(o.kinds) == 0 {
		return drillOffer{}, errors.New("a server needs at least one drill")
	}
	return o, nil
}
