package domain

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func TestFormListsMatchJPCourse(t *testing.T) {
	verbNames := make([]string, len(VerbForms))
	for i, f := range VerbForms {
		verbNames[i] = string(f)
	}
	if !slices.Equal(verbNames, jpcourse.VerbForms) {
		t.Errorf("domain.VerbForms = %v, jpcourse.VerbForms = %v", verbNames, jpcourse.VerbForms)
	}
	adjNames := make([]string, len(AdjForms))
	for i, f := range AdjForms {
		adjNames[i] = string(f)
	}
	if !slices.Equal(adjNames, jpcourse.AdjForms) {
		t.Errorf("domain.AdjForms = %v, jpcourse.AdjForms = %v", adjNames, jpcourse.AdjForms)
	}

	in, err := course.Parse(strings.NewReader(`{"book":"W","lessons":[{"lesson":1,"title":"A","verb_forms":[" te ","nai"],"adjective_forms":["past"],"words":[{"ja":"本","kana":"ほん","zh":"書"}]}]}`), jpcourse.LessonRules)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	c := (*VocabIndex)(nil).BuildCourse(in)
	if l := c.Lessons[0]; len(l.VerbForms) != 2 || l.VerbForms[0] != string(FormTe) || l.VerbForms[1] != string(FormNai) || len(l.AdjForms) != 1 || l.AdjForms[0] != string(AdjPast) {
		t.Errorf("lesson forms = %v and %v, want te, nai and past", l.VerbForms, l.AdjForms)
	}
}

func TestOrdersCoverSampleCourse(t *testing.T) {
	words := testFixtureWords()
	c := testSampleCourse(NewVocabIndex(words))
	ov := OrderVocabulary(words)
	orders := jpcourse.CourseOrders(c, 3, false, ov)
	if len(orders) < 5 {
		t.Fatalf("only %d of sample course sentences cut into chunks", len(orders))
	}
	lessons := map[int]bool{}
	for _, o := range orders {
		lessons[o.Lesson] = true
		if strings.Join(o.Chunks, "") != o.Target {
			t.Errorf("chunks %q do not rejoin to %q", o.Chunks, o.Target)
		}
		if len(o.Chunks) < jpcourse.OrderMinChunks || len(o.Chunks) > jpcourse.OrderMaxChunks {
			t.Errorf("%q has %d chunks", o.Target, len(o.Chunks))
		}
		for _, chunk := range o.Chunks {
			if chunk == "" || strings.HasPrefix(chunk, "、") {
				t.Errorf("%q has a bad chunk %q", o.Target, chunk)
			}
		}
		if o.ItemKey() != o.Target || o.Meaning == "" || o.Course != 7 {
			t.Errorf("order %+v", o)
		}
	}
	for l := 1; l <= 3; l++ {
		if !lessons[l] {
			t.Errorf("lesson %d has no word-order sentence", l)
		}
	}
	for _, o := range jpcourse.CourseOrders(c, 3, true, ov) {
		if o.Lesson != 3 {
			t.Errorf("only lesson 3 asked, got lesson %d", o.Lesson)
		}
	}
}

func TestCourseEditorCutsWithTheWordsOfTheApp(t *testing.T) {
	n4 := func(kanji, kana string) Word { return Word{Kanji: kanji, Kana: kana, Level: LevelN4} }
	n5 := func(kanji, kana string, alts ...string) Word {
		return Word{Kanji: kanji, Kana: kana, Alts: alts, Level: LevelN5}
	}
	for name, pack := range map[string][]Word{
		"no pack":            nil,
		"unrelated words":    {n5("てつだう", "てつだう"), n5("手伝い", "てつだい"), n4("はじめる", "はじめる")},
		"same word at N4":    {n4("すみません", "すみません"), n4("おいしい", "おいしい"), n4("美味しい", "おいしい")},
		"same sound in N5":   {n5("済みません", "すみません"), n5("美味しい", "おいしい"), n5("林檎", "りんご")},
		"another spelling":   {n5("美味しい", "おいしい", "おいしい"), n5("有難う", "ありがとう", "ありがとう")},
		"reading left empty": {n5("とても", "")},
	} {
		t.Run(name, func(t *testing.T) {
			entries := make([]jpcourse.VocabEntry, len(pack))
			for i, w := range pack {
				entries[i] = jpcourse.VocabEntry{Kanji: w.Kanji, Kana: w.Kana, Alts: w.Alts, Level: string(w.Level)}
			}
			app := OrderVocabulary(WithBuiltinWords(pack))
			if pack == nil {
				app = OrderVocabulary(BuiltinWords())
			}
			if editor := jpcourse.OrderVocabulary(entries); !maps.Equal(app, editor) {
				t.Errorf("app cuts with %v, editor with %v", slices.Sorted(maps.Keys(app)), slices.Sorted(maps.Keys(editor)))
			}
		})
	}
}
