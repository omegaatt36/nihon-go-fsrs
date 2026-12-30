package jpquiz

import (
	"maps"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice/practicetest"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestGenerateOnyomiAsksUnstudiedKanji(t *testing.T) {
	rule, _ := domain.OnyomiRuleByID("p")
	studied := make(map[string]bool)
	for _, k := range rule.Kanji() {
		if k.Char != "急" {
			studied[k.Char] = true
		}
	}
	for range 20 {
		q, ok, err := GenerateOnyomi(drill.Focus[domain.OnyomiRule]("p"), studied)
		if err != nil || !ok {
			t.Fatalf("GenerateOnyomi = %v, %v", ok, err)
		}
		if q.Rule.ID != "p" || q.Kanji.Char != "急" || !slices.Contains(q.Options, "キュウ") || len(q.Options) != drill.OptionCount {
			t.Fatalf("question = %s %s %v, want 急 with キュウ among four", q.Rule.ID, q.Kanji.Char, q.Options)
		}
	}
	studied["急"] = true
	if q, ok, _ := GenerateOnyomi(drill.Focus[domain.OnyomiRule]("p"), studied); !ok || q.Kanji.Char == "" {
		t.Error("a rule whose kanji are all studied should still be asked")
	}
	if _, ok, err := GenerateOnyomi(drill.Focus[domain.OnyomiRule]("gone"), nil); ok || err != nil {
		t.Error("an unknown rule should find nothing")
	}
}

func TestStudiedKanji(t *testing.T) {
	repo := &practicetest.StubProgressRepository{
		Introduced: map[string]struct{}{"山": {}, "食べ物\tたべもの": {}},
		Marks:      map[string]string{"国\tくに": domain.MarkKnown, "東\tひがし": domain.MarkNext},
	}
	got, err := StudiedKanji(t.Context(), practice.NewScheduler(repo, Policy()), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"山": true, "食": true, "物": true, "国": true}
	if !maps.Equal(got, want) {
		t.Errorf("studied = %v, want the kanji of introduced items and of words marked known: %v", got, want)
	}
}
