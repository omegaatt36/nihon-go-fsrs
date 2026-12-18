package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestParseCourseTable(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"csv", "book,lesson,title,type,ja,kana,zh,pos\n" +
			"課本,2,第二課,,学生,がくせい,學生,名詞\n" +
			"課本,1,第一課,word,私,わたし,我,代名詞\n" +
			"課本,1,,example,私は学生です。,,我是學生。,\n"},
		{"tsv with bom", "\ufeffbook\tlesson\ttitle\ttype\tja\tkana\tzh\tpos\n" +
			"課本\t2\t第二課\t\t学生\tがくせい\t學生\t名詞\n" +
			"課本\t1\t第一課\tword\t私\tわたし\t我\t代名詞\n" +
			"課本\t1\t\texample\t私は学生です。\t\t我是學生。\t\n"},
		{"columns in any order with blank rows", "ja,zh,lesson,book,kana,type,title\n" +
			"学生,學生,2,課本,がくせい,,第二課\n\n" +
			"私,我,1,課本,わたし,,第一課\n" +
			"私は学生です。,我是學生。,1,課本,,EXAMPLE,\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := ParseCourse(strings.NewReader(tt.body))
			if err != nil {
				t.Fatalf("ParseCourse: %v", err)
			}
			if c.Book != "課本" || !c.Partial || len(c.Lessons) != 2 {
				t.Fatalf("course = %+v, want two partial lessons of 課本", c)
			}
			l1, l2 := c.Lessons[0], c.Lessons[1]
			if l1.Lesson != 1 || l1.Title != "第一課" || l1.Words[0].JA != "私" || l1.Words[0].ZH != "我" {
				t.Errorf("lesson 1 = %+v, want 私 under 第一課", l1)
			}
			if len(l1.Examples) != 1 || l1.Examples[0].JA != "私は学生です。" || l1.Examples[0].ZH != "我是學生。" {
				t.Errorf("lesson 1 examples = %+v, want the example row", l1.Examples)
			}
			if l2.Lesson != 2 || l2.Words[0].Kana != "がくせい" {
				t.Errorf("lesson 2 = %+v, want 学生", l2)
			}
		})
	}
}

func TestParseCourseTableDialogue(t *testing.T) {
	c, err := ParseCourse(strings.NewReader("book,lesson,type,speaker,ja,zh\n" +
		"課本,1,dialogue,A,こんにちは。,午安。\n" +
		"課本,1,dialogue,B,こんにちは。,\n"))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	want := []CourseFileLine{{Speaker: "A", JA: "こんにちは。", ZH: "午安。"}, {Speaker: "B", JA: "こんにちは。"}}
	if got := c.Lessons[0].Dialogue; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("dialogue = %+v, want %+v", got, want)
	}
}

func TestParseCourseTableRejects(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"header only", "book,lesson,ja\n"},
		{"unknown column", "book,lesson,ja,note\n課本,1,私,x\n"},
		{"no ja column", "book,lesson,zh\n課本,1,我\n"},
		{"no lesson number", "book,lesson,ja\n課本,一,私\n"},
		{"two books", "book,lesson,ja\n課本,1,私\n別本,2,学生\n"},
		{"unknown type", "book,lesson,type,ja\n課本,1,grammar,は\n"},
		{"empty word", "book,lesson,ja,zh\n課本,1,,我\n"},
		{"empty dialogue line", "book,lesson,type,ja,zh\n課本,1,dialogue,,我\n"},
		{"bad quoting", "book,lesson,ja\n課本,1,\"私\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseCourse(strings.NewReader(tt.body)); !errors.Is(err, ErrCourseInvalid) {
				t.Errorf("err = %v, want ErrCourseInvalid", err)
			}
		})
	}
}

func TestParseCourseTableSeries(t *testing.T) {
	c, err := ParseCourse(strings.NewReader("book,series,volume,lesson,ja,kana,zh\n" +
		"Workbook,Primer,2,1,本,ほん,書\n" +
		"Workbook,,,2,山,やま,山\n"))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	if c.Series != "Primer" || c.Volume != 2 {
		t.Errorf("series = %q volume %d, want Primer 2 from the first row that names them", c.Series, c.Volume)
	}
	for name, body := range map[string]string{
		"two series":        "book,series,lesson,ja,kana,zh\nW,A,1,本,ほん,書\nW,B,2,山,やま,山\n",
		"unreadable volume": "book,volume,lesson,ja,kana,zh\nW,two,1,本,ほん,書\n",
	} {
		if _, err := ParseCourse(strings.NewReader(body)); err == nil {
			t.Errorf("%s: ParseCourse accepted it", name)
		}
	}
}
