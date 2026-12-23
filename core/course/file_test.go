package course

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The structure checks are the same for every language; only the lesson
// rules passed in decide which conjugation forms a file may name.
func TestParseSeparatesLanguageRules(t *testing.T) {
	const file = `{"book":"Starter English","lesson":1,"words":[{"ja":"apple","kana":"ˈæp.əl","zh":"蘋果"}],"examples":[{"ja":"I eat an apple.","zh":"我吃一顆蘋果。"}],"verb_forms":["past"]}`

	noForms := func(l *FileLesson) error {
		if len(l.VerbForms) > 0 {
			return fmt.Errorf("%w: this language has no verb forms", ErrInvalid)
		}
		return nil
	}
	if _, err := Parse(strings.NewReader(file), noForms); !errors.Is(err, ErrInvalid) {
		t.Errorf("Parse error = %v, want the rules' rejection", err)
	}
	c, err := Parse(strings.NewReader(file), nil)
	if err != nil {
		t.Fatalf("Parse without rules: %v", err)
	}
	if c.Book != "Starter English" || c.Lessons[0].Words[0].Target != "apple" || c.Lessons[0].Examples[0].Target != "I eat an apple." {
		t.Errorf("course = %+v, want the English lesson kept", c)
	}

	missing := `{"book":"Starter English","lesson":1,"words":[{"zh":"蘋果"}]}`
	if _, err := Parse(strings.NewReader(missing), nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("Parse error = %v, want a word with no text rejected for every language", err)
	}
}

func TestParseRunsRulesInLessonOrder(t *testing.T) {
	var seen []int
	rules := func(l *FileLesson) error {
		seen = append(seen, l.Lesson)
		if l.Title != strings.TrimSpace(l.Title) {
			t.Errorf("lesson %d title %q reached the rules untrimmed", l.Lesson, l.Title)
		}
		return nil
	}
	file := `{"book":"Starter English","lessons":[{"lesson":1,"title":" One ","words":[{"ja":"cat"}]},{"lesson":2,"words":[{"ja":"dog"}]}]}`
	if _, err := Parse(strings.NewReader(file), rules); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
		t.Errorf("rules saw lessons %v, want [1 2]", seen)
	}
}

func TestParseWholeBook(t *testing.T) {
	c, err := Parse(strings.NewReader(`{"book":" 課本 ","lessons":[
		{"lesson":2,"words":[{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"}]},
		{"lesson":1,"title":" 第一課 ","words":[{"ja":" 私 ","kana":"わたし","zh":"我"}],"examples":[{"ja":" 私は学生です。 ","zh":"我是學生。"}]}]}`), nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.Book != "課本" || c.Partial || c.Lessons[0].Lesson != 1 || c.Lessons[0].Title != "第一課" || c.Lessons[0].Words[0].Target != "私" {
		t.Errorf("course = %+v, want trimmed and sorted by lesson", c)
	}
	if c.Lessons[0].Examples[0].Target != "私は学生です。" || c.Lessons[1].Words[0].POS != "名詞" {
		t.Errorf("course = %+v, want examples and pos kept", c)
	}
}

func TestParseOneLesson(t *testing.T) {
	c, err := Parse(strings.NewReader(`{"book":"課本","lesson":3,"title":"第三課","words":[{"ja":"テレビ","kana":"テレビ","zh":"電視","pos":"名詞"}],"examples":[{"ja":"テレビを見ます。","zh":"看電視。"}]}`), nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.Book != "課本" || !c.Partial || len(c.Lessons) != 1 || c.Lessons[0].Lesson != 3 || c.Lessons[0].Book != "" {
		t.Errorf("course = %+v, want one partial lesson 3 of 課本", c)
	}
}

func TestParseDialogue(t *testing.T) {
	c, err := Parse(strings.NewReader(`{"book":"課本","lesson":1,"title":"","words":[],"dialogue":[
		{"speaker":" A ","ja":" こんにちは。 ","zh":"午安。"},
		{"ja":"こんにちは。"}]}`), nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []FileLine{{Speaker: "A", Target: "こんにちは。", Meaning: "午安。"}, {Target: "こんにちは。"}}
	if !slices.Equal(c.Lessons[0].Dialogue, want) {
		t.Errorf("dialogue = %+v, want %+v trimmed and in order", c.Lessons[0].Dialogue, want)
	}
	built := Build(c, nil)
	if got := built.Lessons[0].Dialogue; len(got) != 2 || got[0] != (Line{Speaker: "A", Target: "こんにちは。", Meaning: "午安。"}) {
		t.Errorf("built dialogue = %+v, want the parsed lines", got)
	}
}

func TestParseLessonArray(t *testing.T) {
	c, err := Parse(strings.NewReader(`[{"book":"課本","lesson":2,"title":"","words":[]},{"book":"課本","lesson":1,"title":"","words":[]}]`), nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.Book != "課本" || !c.Partial || c.Lessons[0].Lesson != 1 {
		t.Errorf("course = %+v, want partial lessons sorted", c)
	}
}

func TestParseRejects(t *testing.T) {
	for name, body := range map[string]string{
		"not json":         `book: x`,
		"no book":          `{"book":"","lessons":[{"lesson":1,"words":[]}]}`,
		"lesson no book":   `{"lesson":1,"words":[]}`,
		"no lessons":       `{"book":"x","lessons":[]}`,
		"zero lesson":      `{"book":"x","lessons":[{"lesson":0,"words":[]}]}`,
		"duplicate lesson": `{"book":"x","lessons":[{"lesson":1},{"lesson":1}]}`,
		"empty word":       `{"book":"x","lesson":1,"words":[{"zh":"我"}]}`,
		"empty example":    `{"book":"x","lesson":1,"examples":[{"zh":"我"}]}`,
		"empty dialogue":   `{"book":"x","lesson":1,"dialogue":[{"speaker":"A","zh":"我"}]}`,
		"long speaker":     `{"book":"x","lesson":1,"dialogue":[{"speaker":"` + strings.Repeat("あ", 31) + `","ja":"はい。"}]}`,
		"long dialogue":    `{"book":"x","lesson":1,"dialogue":[` + strings.TrimSuffix(strings.Repeat(`{"ja":"はい。"},`, 101), ",") + `]}`,
		"unknown field":    `{"book":"x","lesson":1,"word":[]}`,
		"old field names":  `{"title":"x","lessons":[{"number":1}]}`,
		"mixed books":      `[{"book":"a","lesson":1},{"book":"b","lesson":2}]`,
		"trailing data":    `{"book":"x","lessons":[{"lesson":1}]} {}`,
	} {
		if _, err := Parse(strings.NewReader(body), nil); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}
