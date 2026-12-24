package japanese

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// grammarListExamples is how many of a point's sentences the list shows.
const grammarListExamples = 2

// GrammarListView is the built-in N5 grammar points, to look up and practise.
type GrammarListView struct {
	Points []GrammarListPoint
	// Learned and Started count the points mastered and the points practised
	// at least once.
	Learned int
	Started int
}

// GrammarListPoint is one point with its original explanation. Examples come
// from the data pack, each with the Tatoeba number its licence asks to credit.
type GrammarListPoint struct {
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

func newGrammarListPage(h webpart.Host) webpart.Page {
	return webpart.Page{Name: "grammar", Get: grammarList{h}.serve}
}

type grammarList struct{ webpart.Host }

func (g grammarList) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	learned, err := g.Scheduler().LearnedKeys(r.Context(), userID, domain.ItemGrammar)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load mastered grammar points", "error", err)
	}
	started, err := g.Scheduler().IntroducedKeys(r.Context(), userID, domain.ItemGrammar)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load practised grammar points", "error", err)
	}
	en := webpart.RequestLocale(r) == "en"
	var v GrammarListView
	for _, op := range g.Catalog().OpenGrammar.Points() {
		text := op.Def.ZH
		if en {
			text = op.Def.EN
		}
		p := GrammarListPoint{Key: op.Def.Key, Pattern: op.Def.Pattern, Title: text.Title, Meaning: text.Meaning, Connection: text.Connection, Drillable: len(op.Examples) > 0}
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
			ex := grammarListExample{JA: e.JA, Meaning: meaning, Audio: g.Catalog().ExampleAudio(e.JA)}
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
	if err := g.Render(w, r, "grammar_list", v); err != nil {
		slog.ErrorContext(r.Context(), "failed to render the grammar list", "error", err)
	}
}
