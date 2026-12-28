package editor

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestWordProblems(t *testing.T) {
	seen := map[string]bool{}
	for _, tt := range []struct {
		word course.FileWord
		want []WordProblem
	}{
		{course.FileWord{Target: "駅", Reading: "えき", Meaning: "車站", POS: "名詞"}, nil},
		{course.FileWord{Target: "駅", Reading: "えき", Meaning: "車站", POS: "名詞"}, []WordProblem{WordDuplicated}},
		{course.FileWord{Target: "どこ", Meaning: "哪裡", POS: "代名詞"}, nil},
		{course.FileWord{Target: "店", Meaning: "店", POS: "名詞"}, []WordProblem{WordNoReading}},
		{course.FileWord{Target: "本", Reading: "本", Meaning: "書", POS: "名詞"}, []WordProblem{WordNotKana}},
		{course.FileWord{}, []WordProblem{WordEmpty, WordNoMeaning, WordNoPOS}},
	} {
		if got := wordProblems(tt.word, seen); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %q, want %q", tt.word, got, tt.want)
		}
	}
}
