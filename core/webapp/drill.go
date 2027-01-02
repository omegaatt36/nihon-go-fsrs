package webapp

import (
	"errors"
	"fmt"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

func (h *Handler) courseDrills() []webpart.Drill {
	return []webpart.Drill{h.sentenceDrill(), h.lessonWordDrill(), h.lessonClozeDrill(), h.orderDrill(), h.grammarDrill()}
}

func (h *Handler) drill(kind study.ItemKind) (webpart.Drill, bool) {
	if !slices.Contains(h.drillKinds, kind) {
		return webpart.Drill{}, false
	}
	return h.drills[kind], true
}

func (h *Handler) drillFor(kind string) (webpart.Drill, bool) {
	return h.drill(study.ItemKind(kind))
}

func (h *Handler) defaultDrill() webpart.Drill {
	return h.drills[h.drillKinds[0]]
}

type offeredDrillView struct {
	Kind         study.ItemKind
	Title        string `json:",omitempty"`
	TitleEN      string `json:",omitempty"`
	Hint         string `json:",omitempty"`
	HintEN       string `json:",omitempty"`
	Badge        string `json:",omitempty"`
	CourseWords  bool   `json:",omitempty"`
	ListenHint   string `json:",omitempty"`
	ListenHintEN string `json:",omitempty"`
	Typed        bool   `json:",omitempty"`
}

var reservedKinds = []study.ItemKind{
	"kana", "vocab", "verb", "adjective", "particle", "cloze", "counter", "kanji", "onyomi",
	drill.KindSentence, drill.KindLessonWord, drill.KindLessonCloze, drill.KindOrder, drill.KindGrammar, drill.KindShadow, "due", "checkpoint", "mistakes",
}

type drillOffer struct {
	kinds  []study.ItemKind
	drills map[study.ItemKind]webpart.Drill
	views  []offeredDrillView
	words  progress.CourseWords
}

func (h *Handler) newDrillOffer(own []webpart.Drill, kinds []study.ItemKind, brought []drill.ChoiceDrill) (drillOffer, error) {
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
		if _, taken := o.drills[d.Kind]; taken || slices.Contains(reservedKinds, d.Kind) {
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
