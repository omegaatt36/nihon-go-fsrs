package domain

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

func TestLessonCheckPoolPick(t *testing.T) {
	tests := []struct {
		name string
		pool LessonCheckPool
		want map[study.ItemKind]int
	}{
		{
			"full lesson keeps the quotas",
			LessonCheckPool{WordKind: ItemVocab, Words: keys("w", 20), Sentences: keys("s", 6), Grammar: keys("g", 3), Orders: keys("o", 4)},
			map[study.ItemKind]int{ItemVocab: 6, ItemSentence: 2, ItemGrammar: 1, ItemOrder: 1},
		},
		{
			"words fill what the lesson lacks",
			LessonCheckPool{WordKind: ItemVocab, Words: keys("w", 20), Sentences: keys("s", 1)},
			map[study.ItemKind]int{ItemVocab: 9, ItemSentence: 1},
		},
		{
			"small lesson asks everything",
			LessonCheckPool{WordKind: ItemVocab, Words: keys("w", 3), Orders: keys("o", 1)},
			map[study.ItemKind]int{ItemVocab: 3, ItemOrder: 1},
		},
		{
			"too little to ask",
			LessonCheckPool{WordKind: ItemVocab, Words: keys("w", 2), Grammar: keys("g", 1)},
			map[study.ItemKind]int{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := tt.pool.Pick(42)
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
			if again := tt.pool.Pick(42); !slices.Equal(items, again) {
				t.Errorf("same seed picked %v then %v", items, again)
			}
		})
	}
}

func TestLessonCheckScoreCountsFirstAnswers(t *testing.T) {
	items := []LessonCheckItem{{ItemVocab, "a"}, {ItemVocab, "b"}, {ItemSentence, "c"}}
	answers := []study.AnswerRecord{
		{ItemKind: ItemVocab, ItemKey: "a", Correct: false},
		{ItemKind: ItemVocab, ItemKey: "a", Correct: true},
		{ItemKind: ItemSentence, ItemKey: "c", Correct: true},
		{ItemKind: ItemVocab, ItemKey: "z", Correct: true},
		{ItemKind: ItemSentence, ItemKey: "b", Correct: true},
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
