package webapp

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// japaneseParams wires the Japanese app's drills into p the way its server
// does, over quizzes. Params that already list their drills keep them.
func japaneseParams(quizzes practice.Quizzes, p Params) Params {
	cat := p.Catalog
	if cat == nil {
		cat = domain.DefaultCatalog()
	}
	p.LanguageParts = japanese.Parts(quizzes)
	p.MockExams = quizzes.MockExams(cat.Kanji)
	if p.Drills == nil {
		p.Drills = domain.JapaneseDrills
	}
	return p
}

func newJapaneseHandler(quizzes practice.Quizzes, p Params) (*Handler, error) {
	return newHandler(japaneseParams(quizzes, p))
}

// japaneseDrill builds one Japanese drill for h over quizzes, to swap in for
// the one it started with.
func japaneseDrill(t *testing.T, h *Handler, quizzes practice.Quizzes, kind study.ItemKind) webpart.Drill {
	t.Helper()
	for _, d := range japanese.Parts(quizzes)(drillHost{h}).Drills {
		if d.Kind == kind {
			return d
		}
	}
	t.Fatalf("no Japanese drill %q", kind)
	return webpart.Drill{}
}
