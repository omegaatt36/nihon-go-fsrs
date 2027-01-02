package drill

import (
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func harborForms(word string) []course.WordForm {
	head, rest, _ := strings.Cut(word, " ")
	if rest != "" {
		rest = " " + rest
	}
	return []course.WordForm{{Text: word}, {Text: head + "ed" + rest, Name: "past"}}
}

func harborCourse(sentences ...course.Example) course.Course {
	return course.Course{ID: 7, Lessons: []course.Lesson{
		{Number: 1, Entries: []course.Entry{
			{Word: "ship", Meaning: "船", POS: "noun"},
			{Word: "sail", Meaning: "航行", POS: "verb"},
			{Word: "rope", Meaning: "繩子", POS: "noun"},
			{Word: "harbor", Meaning: "港口", POS: "noun"},
			{Word: "lighthouse", Meaning: "燈塔", POS: "noun"},
		}},
		{Number: 2, Examples: sentences, Entries: []course.Entry{
			{Word: "look for", Meaning: "尋找", POS: "phrase"},
			{Word: "boat", Meaning: "船；小艇", POS: "noun"},
			{Word: "load", Meaning: "裝貨", POS: "verb"},
			{Word: "anchor", Meaning: "下錨", POS: "verb"},
			{Word: "repair", Meaning: "修理", POS: "verb"},
		}},
	}}
}

func TestClozeBookFindsTheWordInItsSentences(t *testing.T) {
	for _, tt := range []struct {
		name     string
		sentence string
		word     string
		blank    string
	}{
		{"as written", "We can repair the door.", "repair", "repair"},
		{"at the start", "Repair the door first.", "repair", "Repair"},
		{"before punctuation", "Can they repair?", "repair", "repair"},
		{"phrase", "We look for the key.", "look for", "look for"},
		{"inflected phrase", "We looked for the key.", "look for", ""},
		{"phrase cut by a comma", "Look, for once.", "look for", ""},
		{"inside another word", "The repairman is here.", "repair", ""},
		{"twice", "They repair and repair.", "repair", ""},
		{"a word of a later lesson", "The rope is long.", "rope", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := harborCourse(course.Example{Target: tt.sentence, Meaning: "意思"})
			if tt.name == "a word of a later lesson" {
				c.Lessons[0].Number, c.Lessons[1].Number = 1, 3
			}
			items := NewClozeBook(c, harborForms).Items(3, false)
			i := slices.IndexFunc(items, func(item LessonCloze) bool { return item.Text == tt.word })
			if tt.blank == "" {
				if i >= 0 {
					t.Errorf("asks %+v, want the sentence left out", items[i].Gaps)
				}
				return
			}
			if i < 0 || len(items[i].Gaps) != 1 {
				t.Fatalf("items = %+v, want %q asked once", items, tt.word)
			}
			g := items[i].Gaps[0]
			if g.Blank != tt.blank || g.Before+g.Blank+g.After != tt.sentence {
				t.Errorf("gap = %+v, want %q left out", g, tt.blank)
			}
			if got, ok := items[i].Gap(g.Before, g.After); !ok || got.Blank != tt.blank {
				t.Errorf("Gap(%q, %q) = %+v, %v", g.Before, g.After, got, ok)
			}
			if _, ok := items[i].Gap(g.Before, ""); ok {
				t.Error("found a sentence the course does not have")
			}
		})
	}
}

func TestClozeBookItemsOfALesson(t *testing.T) {
	c := harborCourse(course.Example{Target: "We can repair the door.", Meaning: "我們能修門。"})
	c.Lessons[0].Examples = []course.Example{{Target: "The ship is big.", Meaning: "很大。"}}
	book := NewClozeBook(c, harborForms)
	for _, tt := range []struct {
		through int
		only    bool
		want    []string
	}{{1, false, []string{"ship"}}, {2, true, []string{"repair"}}, {2, false, []string{"ship", "repair"}}} {
		var got []string
		for _, item := range book.Items(tt.through, tt.only) {
			got = append(got, item.Text)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Items(%d, %v) = %q, want %q", tt.through, tt.only, got, tt.want)
		}
	}
}

func TestClozeBookWrongOptions(t *testing.T) {
	for _, tt := range []struct {
		name   string
		course course.Course
		word   string
		want   []string
		never  []string
	}{
		{
			name:   "come from the same part of speech",
			course: harborCourse(course.Example{Target: "We can repair it.", Meaning: "我們能修它。"}),
			word:   "repair", want: []string{"sail", "load", "anchor"},
		},
		{
			name:   "never fit the translation or share the meaning",
			course: harborCourse(course.Example{Target: "The boat is by the lighthouse.", Meaning: "小艇在燈塔旁邊。"}),
			word:   "boat", never: []string{"ship", "lighthouse"},
		},
		{
			name:   "start with a capital where the sentence does",
			course: harborCourse(course.Example{Target: "Repair it now.", Meaning: "現在就修它。"}),
			word:   "repair", want: []string{"Sail", "Load", "Anchor"},
		},
		{
			name: "have the form of the answer, as the course spells it",
			course: harborCourse(
				course.Example{Target: "We repaired it.", Meaning: "我們修好了它。"},
				course.Example{Target: "They loaded it.", Meaning: "他們裝了貨。"},
				course.Example{Target: "She sailed home.", Meaning: "她坐船回家。"},
				course.Example{Target: "Anchored ships wait.", Meaning: "它們在等。"},
			),
			word: "repair", want: []string{"loaded", "sailed", "anchored"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			book := NewClozeBook(tt.course, harborForms)
			items := book.Items(2, false)
			i := slices.IndexFunc(items, func(item LessonCloze) bool { return item.Text == tt.word })
			if i < 0 {
				t.Fatalf("items = %+v, want %q", items, tt.word)
			}
			for range 20 {
				q, ok := book.Ask(items[i])
				if !ok || len(q.Options) != OptionCount || !slices.Contains(q.Options, q.Gap.Blank) {
					t.Fatalf("question = %+v (%v), want four options with the answer", q, ok)
				}
				for _, w := range tt.want {
					if !slices.Contains(q.Options, w) {
						t.Errorf("options %q lack %q", q.Options, w)
					}
				}
				for _, w := range tt.never {
					if slices.Contains(q.Options, w) {
						t.Errorf("options %q offer %q, which is right too", q.Options, w)
					}
				}
			}
		})
	}
}

func TestClozeBookNeedsEnoughWrongOptions(t *testing.T) {
	c := harborCourse(
		course.Example{Target: "We repaired it.", Meaning: "我們修好了它。"},
		course.Example{Target: "They loaded it.", Meaning: "他們裝了貨。"},
	)
	if items := NewClozeBook(c, harborForms).Items(2, false); len(items) != 0 {
		t.Errorf("items = %+v, want none when the course has two words in that form", items)
	}
	if _, ok := (ClozeBook{}).Ask(LessonCloze{}); ok {
		t.Error("asked a word without a sentence")
	}
}
