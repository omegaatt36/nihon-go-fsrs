package editor

import (
	"os"
	"path/filepath"
	"reflect"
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

func newTestVocab(t *testing.T, words string) *VocabCatalog {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "words.json"), []byte(words), 0o600); err != nil {
		t.Fatal(err)
	}
	vocab, err := LoadVocabDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return vocab
}

func previewOf(t *testing.T, word course.FileWord, vocab *VocabCatalog) WordPreview {
	t.Helper()
	ws := NewTemplateWorkspace()
	ws.Book.Lessons[0].Words[0] = word
	return NewSession(ws, vocab, Folder{}).View().WordPreview()
}

func TestWordPreviewAsksWhatTheAppAsks(t *testing.T) {
	for name, tt := range map[string]struct {
		word     course.FileWord
		mismatch bool
		want     []WordQuestion
	}{
		"kanji": {course.FileWord{Target: "駅", Reading: "えき", Meaning: "車站"}, false, []WordQuestion{
			{Drill: KanjiToReading, Prompt: "駅", Answer: "えき"},
			{Drill: ReadingToMeaning, Prompt: "えき", Answer: "車站"},
			{Drill: MeaningToWord, Prompt: "車站", Answer: "駅"},
			{Drill: LessonWord, Prompt: "車站", Answer: "駅", Choices: []string{"切符", "電車", "買う"}},
		}},
		"kana only": {course.FileWord{Target: "どこ", Meaning: "哪裡"}, false, []WordQuestion{
			{Drill: ReadingToMeaning, Prompt: "どこ", Answer: "哪裡"},
			{Drill: MeaningToWord, Prompt: "哪裡", Answer: "どこ"},
			{Drill: LessonWord, Prompt: "哪裡", Answer: "どこ", Choices: []string{"切符", "電車", "買う"}},
		}},
		"reading does not fit": {course.FileWord{Target: "食べる", Reading: "たべり"}, true, []WordQuestion{
			{Drill: ReadingToMeaning, Prompt: "たべり"},
			{Drill: MeaningToWord, Answer: "食べる"},
		}},
		"no reading": {course.FileWord{Target: "店"}, false, nil},
	} {
		if got := previewOf(t, tt.word, nil); !reflect.DeepEqual(got.Questions, tt.want) || got.Mismatch != tt.mismatch {
			t.Errorf("%s: %+v, mismatch %v", name, got.Questions, got.Mismatch)
		}
	}
}

func TestWordPreviewUsesThePackEntry(t *testing.T) {
	vocab := newTestVocab(t, `[{"Kanji":"駅","Kana":"えき","Simple":"站","Level":"N5","Audio":"a.mp3"}]`)
	got := previewOf(t, course.FileWord{Target: "駅", Reading: "えき", Meaning: "車站"}, vocab)
	if !got.Match.Matched || got.Questions[1].Answer != "站" || got.Questions[3].Prompt != "車站" {
		t.Fatalf("%+v", got)
	}
}
