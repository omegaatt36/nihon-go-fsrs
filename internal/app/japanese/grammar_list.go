package japanese

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const grammarListExamples = 2

type GrammarListView struct {
	Points  []GrammarListPoint
	Learned int
	Started int
}

type GrammarListPoint struct {
	Key        string
	Pattern    string
	Title      string
	Meaning    string
	Connection string
	Examples   []grammarListExample
	Drillable  bool
	Learned    bool
	Started    bool
}

type grammarListExample struct {
	JA      string
	Meaning string
	Audio   string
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
