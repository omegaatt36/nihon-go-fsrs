package drill

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func deadlineGrammar(t *testing.T, options ...string) course.CourseGrammar {
	t.Helper()
	p, err := course.NewGrammarPoint(course.GrammarPointDef{
		Key: "deadline", Blanks: []string{` (by|until|till) `}, Options: options, Alike: [][]string{{"until", "till"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return course.CourseGrammar{Point: p, Examples: p.BlankExamples([]course.Example{
		{Target: "Finish it by Friday.", Meaning: "星期五前做完。"},
		{Target: "We wait until Friday.", Meaning: "我們等到星期五。"},
		{Target: "We wait till Friday.", Meaning: "我們等到星期五。"},
	})}
}

func TestGenerateGrammar(t *testing.T) {
	g := deadlineGrammar(t, "by", "until", "till", "since", "during", "of")
	for range 50 {
		q, ok := GenerateGrammar(g)
		if !ok {
			t.Fatal("GenerateGrammar failed")
		}
		if len(q.Options) != OptionCount || !slices.Contains(q.Options, q.Answer) || q.Answer != q.Example.Blank {
			t.Fatalf("question = %+v", q)
		}
		if sorted := slices.Sorted(slices.Values(q.Options)); len(slices.Compact(sorted)) != OptionCount {
			t.Fatalf("an option repeats in %v", q.Options)
		}
		if q.Answer == "till" {
			t.Fatal("asked a sentence that repeats the frame and translation of another")
		}
		if q.Answer == "until" && slices.Contains(q.Options, "till") {
			t.Fatalf("alike forms offered together: %v", q.Options)
		}
	}
}

func TestGenerateGrammarNeedsASentence(t *testing.T) {
	g := deadlineGrammar(t, "by", "until", "till", "since", "during", "of")
	g.Examples = nil
	if _, ok := GenerateGrammar(g); ok {
		t.Error("GenerateGrammar with no sentence succeeded")
	}
}

func TestGenerateGrammarSkipsBlanksWithTooFewOptions(t *testing.T) {
	g := deadlineGrammar(t, "by", "until", "till", "since")
	for range 20 {
		if q, ok := GenerateGrammar(g); !ok || q.Answer != "by" {
			t.Fatalf("question = %+v, %v; want the one blank with three wrong options", q, ok)
		}
	}
	g = deadlineGrammar(t, "by", "until", "till")
	if _, ok := GenerateGrammar(g); ok || CanAskGrammar(g) {
		t.Error("a question without three wrong options")
	}
}
