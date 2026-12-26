package webapp

import (
	"errors"
	"fmt"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// courseDrills are the drills every study language shares, as they ask from
// the learner's own courses.
func (h *Handler) courseDrills() []webpart.Drill {
	return []webpart.Drill{h.sentenceDrill(), h.lessonWordDrill()}
}

// drill returns the drill for a kind when this server offers it.
func (h *Handler) drill(kind study.ItemKind) (webpart.Drill, bool) {
	if !slices.Contains(h.drillKinds, kind) {
		return webpart.Drill{}, false
	}
	return h.drills[kind], true
}

// drillFor returns the drill for a kind as a client sent it.
func (h *Handler) drillFor(kind string) (webpart.Drill, bool) {
	return h.drill(study.ItemKind(kind))
}

// defaultDrill serves a request whose kind names no drill this server offers.
func (h *Handler) defaultDrill() webpart.Drill {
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
	// CourseWords marks the drill the course pages open for a lesson's words.
	CourseWords bool `json:",omitempty"`
	// ListenHint, ListenHintEN and Typed: see practice.ChoiceDrill.
	ListenHint   string `json:",omitempty"`
	ListenHintEN string `json:",omitempty"`
	Typed        bool   `json:",omitempty"`
}

// reservedKinds name something else where a drill's kind goes: the shadowing
// cards, and the quiz rounds that mix drills.
var reservedKinds = []study.ItemKind{domain.ItemShadow, "due", "checkpoint", "mistakes"}

// drillOffer is the drills a server offers.
type drillOffer struct {
	// kinds are in listing order, the drills the app brought last.
	kinds []study.ItemKind
	// drills also holds the drills outside kinds, which old progress and
	// saved corrections can still name.
	drills map[study.ItemKind]webpart.Drill
	views  []offeredDrillView
	// words names the offered drill that asks a course's words; without one its
	// Key finds none.
	words progress.CourseWords
}

// newDrillOffer offers the drills of kinds, out of own, and then the ones the
// app brought as data. It rejects an offer it cannot serve: no drills, an
// unknown kind, a kind listed twice or an incomplete drill.
func (h *Handler) newDrillOffer(own []webpart.Drill, kinds []study.ItemKind, brought []practice.ChoiceDrill) (drillOffer, error) {
	o := drillOffer{drills: make(map[study.ItemKind]webpart.Drill, len(own)+len(brought))}
	for _, d := range own {
		if _, taken := o.drills[d.Kind]; taken {
			return drillOffer{}, fmt.Errorf("drill %q is built twice", d.Kind)
		}
		o.drills[d.Kind] = d
	}
	for _, kind := range kinds {
		if _, ok := o.drills[kind]; !ok {
			return drillOffer{}, fmt.Errorf("drill %q is not registered", kind)
		}
		if slices.Contains(o.kinds, kind) {
			return drillOffer{}, fmt.Errorf("drill %q is listed twice", kind)
		}
		o.kinds = append(o.kinds, kind)
		view := offeredDrillView{Kind: kind}
		if key := o.drills[kind].CourseKey; key != nil && o.words.Key == nil {
			o.words, view.CourseWords = progress.CourseWords{Kind: kind, Key: key}, true
		}
		o.views = append(o.views, view)
	}
	for _, d := range brought {
		if err := d.Validate(); err != nil {
			return drillOffer{}, err
		}
		if _, taken := o.drills[d.Kind]; taken || slices.Contains(domain.ItemKinds, d.Kind) || slices.Contains(reservedKinds, d.Kind) {
			return drillOffer{}, fmt.Errorf("choice drill kind %q is already taken", d.Kind)
		}
		o.drills[d.Kind] = h.choiceDrill(d)
		o.kinds = append(o.kinds, d.Kind)
		o.views = append(o.views, offeredDrillView{
			Kind: d.Kind, Title: d.Title, TitleEN: d.TitleEN, Hint: d.Hint, HintEN: d.HintEN, Badge: d.Badge,
			ListenHint: d.ListenHint, ListenHintEN: d.ListenHintEN, Typed: d.Typed,
		})
	}
	if len(o.kinds) == 0 {
		return drillOffer{}, errors.New("a server needs at least one drill")
	}
	if o.words.Key == nil {
		o.words.Key = func(course.Entry) string { return "" }
	}
	return o, nil
}
