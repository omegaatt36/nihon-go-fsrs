package webapp

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// grammarListExamples is how many of a point's sentences the list shows.
const grammarListExamples = 2

// grammarListView is the built-in N5 grammar points, to look up and practise.
type grammarListView struct {
	Points []grammarListPoint
	// Learned and Started count the points mastered and the points practised
	// at least once.
	Learned int
	Started int
}

// grammarListPoint is one point with its original explanation. Examples come
// from the data pack, each with the Tatoeba number its licence asks to credit.
type grammarListPoint struct {
	Key        string
	Pattern    string
	Title      string
	Meaning    string
	Connection string
	Examples   []grammarListExample
	// Drillable is true when the pack gave the point sentences to practise with.
	Drillable bool
	Learned   bool
	Started   bool
}

type grammarListExample struct {
	JA      string
	Meaning string
	Audio   string
	// Tatoeba is the sentence's Tatoeba number; zero for another source.
	Tatoeba int
}

func (h *Handler) handleGrammarList(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	learned, err := h.scheduler.LearnedKeys(r.Context(), userID, domain.ItemGrammar)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load mastered grammar points", "error", err)
	}
	started, err := h.scheduler.IntroducedKeys(r.Context(), userID, domain.ItemGrammar)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load practised grammar points", "error", err)
	}
	en := webpart.RequestLocale(r) == "en"
	var v grammarListView
	for _, op := range h.catalog.OpenGrammar.Points() {
		text := op.Def.ZH
		if en {
			text = op.Def.EN
		}
		p := grammarListPoint{Key: op.Def.Key, Pattern: op.Def.Pattern, Title: text.Title, Meaning: text.Meaning, Connection: text.Connection, Drillable: len(op.Examples) > 0}
		_, p.Learned = learned[p.Key]
		_, p.Started = started[p.Key]
		for _, e := range op.Examples {
			if len(p.Examples) == grammarListExamples {
				break
			}
			meaning := e.ZH
			if en || meaning == "" {
				meaning = e.EN
			}
			ex := grammarListExample{JA: e.JA, Meaning: meaning, Audio: h.catalog.ExampleAudio(e.JA)}
			if strings.EqualFold(e.Source, "tatoeba") {
				ex.Tatoeba = e.ID
			}
			p.Examples = append(p.Examples, ex)
		}
		if p.Learned {
			v.Learned++
		}
		if p.Started {
			v.Started++
		}
		v.Points = append(v.Points, p)
	}
	if err := h.render(w, r, "grammar_list", v); err != nil {
		slog.ErrorContext(r.Context(), "failed to render the grammar list", "error", err)
	}
}
