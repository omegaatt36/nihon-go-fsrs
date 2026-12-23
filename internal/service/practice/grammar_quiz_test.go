package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func grammarFixture() domain.CourseGrammar {
	c := domain.Course{ID: 3, Title: "Sample Japanese 1", Lessons: []domain.CourseLesson{{
		Number: 2,
		Examples: []domain.CourseExample{
			{Target: "これは机です。", Meaning: "這是桌子。"},
			{Target: "それは本です。", Meaning: "那是書。"},
			{Target: "あれは車です。", Meaning: "那是車子。"},
		},
	}}}
	for _, g := range testutil.GrammarCatalog().CourseGrammar(c, 2, true) {
		if g.ItemKey() == "sample-02-kore" {
			return g
		}
	}
	panic("fixture lacks sample-02-kore")
}

func TestGenerateGrammar(t *testing.T) {
	g := grammarFixture()
	for range 50 {
		q, ok := GenerateGrammar(g)
		if !ok {
			t.Fatal("GenerateGrammar failed")
		}
		if len(q.Options) != optionCount || !slices.Contains(q.Options, q.Answer) || q.Answer != q.Example.Blank {
			t.Fatalf("question = %+v", q)
		}
		seen := map[string]bool{}
		for _, o := range q.Options {
			if seen[o] {
				t.Fatalf("option %q repeats in %v", o, q.Options)
			}
			seen[o] = true
		}
		// それ and あれ both read 那 in Chinese, so neither stands in for the other.
		if q.Answer == "それ" && slices.Contains(q.Options, "あれ") || q.Answer == "あれ" && slices.Contains(q.Options, "それ") {
			t.Fatalf("alike forms offered together: %v for %q", q.Options, q.Answer)
		}
	}
}

func TestGenerateGrammarNeedsASentence(t *testing.T) {
	g := grammarFixture()
	g.Examples = nil
	if _, ok := GenerateGrammar(g); ok {
		t.Error("GenerateGrammar with no sentence succeeded")
	}
}

func TestFocusGrammarPicker(t *testing.T) {
	pool := []domain.CourseGrammar{grammarFixture()}
	if got := pickIndex(t, FocusGrammarPicker("sample-02-kore"), pool); got != 0 {
		t.Errorf("picked %d, want 0", got)
	}
	if got := pickIndex(t, FocusGrammarPicker("nope"), pool); got != -1 {
		t.Errorf("picked %d for a missing key, want -1", got)
	}
}
