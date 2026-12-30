package learner

import (
	"slices"
	"strconv"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func keys(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + strconv.Itoa(i)
	}
	return out
}

const (
	testWord     study.ItemKind = "word"
	testSentence study.ItemKind = "sentence"
	testGrammar  study.ItemKind = "grammar"
	testOrder    study.ItemKind = "order"
)

func TestPickLessonCheck(t *testing.T) {
	part := func(kind study.ItemKind, prefix string, most int) func(n int) LessonCheckPart {
		return func(n int) LessonCheckPart { return LessonCheckPart{Kind: kind, Keys: keys(prefix, n), Most: most} }
	}
	sentences, grammar, orders := part(testSentence, "s", 2), part(testGrammar, "g", 1), part(testOrder, "o", 1)
	words := part(testWord, "w", LessonCheckSize)
	tests := []struct {
		name  string
		parts []LessonCheckPart
		want  map[study.ItemKind]int
	}{
		{
			"full lesson keeps the quotas",
			[]LessonCheckPart{sentences(6), grammar(3), orders(4), words(20)},
			map[study.ItemKind]int{testWord: 6, testSentence: 2, testGrammar: 1, testOrder: 1},
		},
		{
			"words fill what the lesson lacks",
			[]LessonCheckPart{sentences(1), grammar(0), orders(0), words(20)},
			map[study.ItemKind]int{testWord: 9, testSentence: 1},
		},
		{
			"small lesson asks everything",
			[]LessonCheckPart{sentences(0), grammar(0), orders(1), words(3)},
			map[study.ItemKind]int{testWord: 3, testOrder: 1},
		},
		{
			"too little to ask",
			[]LessonCheckPart{sentences(0), grammar(1), orders(0), words(2)},
			map[study.ItemKind]int{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := PickLessonCheck(42, tt.parts...)
			got := map[study.ItemKind]int{}
			for _, it := range items {
				got[it.Kind]++
			}
			for kind, n := range tt.want {
				if got[kind] != n {
					t.Errorf("%s questions = %d, want %d (all: %v)", kind, got[kind], n, got)
				}
			}
			if len(got) != len(tt.want) {
				t.Errorf("kinds = %v, want %v", got, tt.want)
			}
			if again := PickLessonCheck(42, tt.parts...); !slices.Equal(items, again) {
				t.Errorf("same seed picked %v then %v", items, again)
			}
		})
	}
}

func TestLessonCheckScoreCountsFirstAnswers(t *testing.T) {
	items := []LessonCheckItem{{testWord, "a"}, {testWord, "b"}, {testSentence, "c"}}
	answers := []study.AnswerRecord{
		{ItemKind: testWord, ItemKey: "a", Correct: false},
		{ItemKind: testWord, ItemKey: "a", Correct: true},
		{ItemKind: testSentence, ItemKey: "c", Correct: true},
		{ItemKind: testWord, ItemKey: "z", Correct: true},
		{ItemKind: testSentence, ItemKey: "b", Correct: true},
	}
	correct, answered := LessonCheckScore(items, answers)
	if correct != 1 || answered != 2 {
		t.Errorf("score = %d right of %d answered, want 1 of 2", correct, answered)
	}
}

func TestLessonCheckPasses(t *testing.T) {
	tests := []struct {
		correct, total int
		want           bool
	}{
		{8, 10, true},
		{7, 10, false},
		{4, 5, true},
		{0, 0, false},
	}
	for _, tt := range tests {
		if got := LessonCheckPasses(tt.correct, tt.total); got != tt.want {
			t.Errorf("LessonCheckPasses(%d, %d) = %v, want %v", tt.correct, tt.total, got, tt.want)
		}
	}
}
