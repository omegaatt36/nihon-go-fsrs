package jpquiz

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func grammarFixture() course.CourseGrammar {
	c := course.Course{ID: 3, Title: "Sample Japanese 1", Lessons: []course.Lesson{{
		Number: 2,
		Examples: []course.Example{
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
		if len(q.Options) != drill.OptionCount || !slices.Contains(q.Options, q.Answer) || q.Answer != q.Example.Blank {
			t.Fatalf("question = %+v", q)
		}
		seen := map[string]bool{}
		for _, o := range q.Options {
			if seen[o] {
				t.Fatalf("option %q repeats in %v", o, q.Options)
			}
			seen[o] = true
		}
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

func TestGenerateGrammarSkipsBlanksWithTooFewOptions(t *testing.T) {
	g := grammarFixture()
	g.Point.Options = []string{"これ", "それ", "あれ", "どれ"}
	for range 20 {
		if q, ok := GenerateGrammar(g); !ok || q.Answer != "これ" {
			t.Fatalf("question = %+v, %v; want the one blank with three wrong options", q, ok)
		}
	}
	g.Point.Options = g.Point.Options[:3]
	if _, ok := GenerateGrammar(g); ok || CanAskGrammar(g) {
		t.Error("a question without three wrong options")
	}
}
