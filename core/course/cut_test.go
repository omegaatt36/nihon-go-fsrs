package course

import (
	"slices"
	"testing"
)

func TestWordCutter(t *testing.T) {
	cutter := WordCutter{Leading: []string{"a", "the", "my"}}
	for _, tt := range []struct {
		sentence string
		want     []string
	}{
		{"She reads every day.", []string{"She", "reads", "every", "day."}},
		{"The cat sat on my old chair.", []string{"The cat", "sat", "on", "my old", "chair."}},
		{"Look into the noise, please.", []string{"Look into", "the noise,", "please."}},
		{"Can you look into it?", []string{"Can", "you", "look into", "it?"}},
		{"I will look, into the box.", []string{"I", "will", "look,", "into", "the box."}},
		{"We should look into", []string{"We", "should", "look into"}},
		{"This one is for the", []string{"This", "one", "is", "for", "the"}},
		{"Yes, please.", nil},
		{"one two three four five six seven eight nine", nil},
		{"It rained. We stayed home.", nil},
		{"“Why?” she asked me.", nil},
		{"Two  spaces are odd.", nil},
		{"私は学校へ行きます。", nil},
	} {
		t.Run(tt.sentence, func(t *testing.T) {
			c := Course{ID: 7, Lessons: []Lesson{
				{Number: 1, Entries: []Entry{{Word: "look into", Meaning: "調查"}, {Word: "cat", Meaning: "貓"}}},
				{Number: 2, Examples: []Example{{Target: tt.sentence, Meaning: "意思"}}},
			}}
			got := cutter.Cut(c, 2, false)
			if tt.want == nil {
				if len(got) != 0 {
					t.Errorf("cut into %q, want it left out", got[0].Chunks)
				}
				return
			}
			if len(got) != 1 || !slices.Equal(got[0].Chunks, tt.want) {
				t.Fatalf("cut = %+v, want %q", got, tt.want)
			}
			if s := got[0]; s.Join(s.Chunks) != tt.sentence || s.ItemKey() != tt.sentence || s.Course != 7 || s.Lesson != 2 {
				t.Errorf("sentence = %+v, want the original one", s)
			}
			if len(cutter.Cut(c, 1, false)) != 0 || len(cutter.Cut(c, 2, true)) != 1 {
				t.Error("want only the sentences of the lessons asked for")
			}
		})
	}
}
