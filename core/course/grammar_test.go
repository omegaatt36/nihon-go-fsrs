package course

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseGrammarFile(t *testing.T) {
	valid := "\ufeff  {\"book\":\"Note 1\",\"points\":[{\"key\":\"p1\",\"lesson\":1,\"title\":\"T\",\"pattern\":\"P\",\"note\":\"N\",\"blanks\":[\"(is)\"],\"options\":[\"is\",\"are\"]}]}  "
	file, err := ParseGrammarFile(strings.NewReader(valid))
	if err != nil {
		t.Fatalf("ParseGrammarFile valid: %v", err)
	}
	if file.Book != "Note 1" || len(file.Points) != 1 || file.Points[0].Key != "p1" {
		t.Fatalf("got %+v", file)
	}

	cases := map[string]string{
		"unknown field": `{"book":"Note 1","extra":1,"points":[]}`,
		"trailing json": `{"book":"Note 1","points":[]} {}`,
		"malformed":     `{"book":`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseGrammarFile(strings.NewReader(body)); !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}

	t.Run("oversized", func(t *testing.T) {
		big := bytes.Repeat([]byte(" "), MaxBytes+1)
		if _, err := ParseGrammarFile(bytes.NewReader(big)); !errors.Is(err, ErrInvalid) {
			t.Errorf("err = %v, want ErrInvalid", err)
		}
	})
}

func TestNewGrammarPointAndCatalogValidation(t *testing.T) {
	def := GrammarPointDef{
		Key:     " p1 ",
		Title:   "Be verb",
		Pattern: "S be C",
		Note:    "note",
		Blanks:  []string{` (is|are) `},
		Options: []string{"is", "are", "was", "were"},
		Alike:   [][]string{{"is", "are"}},
	}
	p, err := NewGrammarPoint(def)
	if err != nil {
		t.Fatalf("NewGrammarPoint without lesson: %v", err)
	}
	def.Options[0] = "changed"
	def.Alike[0][0] = "changed"
	if p.Key != "p1" || p.Options[0] != "is" || p.Alike[0][0] != "is" {
		t.Fatalf("point mutated through input slices: %+v", p)
	}
	if !slices.Equal(p.BlankPatterns(), []string{` (is|are) `}) {
		t.Errorf("BlankPatterns = %v", p.BlankPatterns())
	}

	badPoints := map[string]GrammarPointDef{
		"empty key":    {Blanks: []string{"(a)"}, Options: []string{"a"}},
		"no blanks":    {Key: "k", Options: []string{"a"}},
		"no options":   {Key: "k", Blanks: []string{"(a)"}},
		"bad regex":    {Key: "k", Blanks: []string{"([a"}, Options: []string{"a"}},
		"no cap group": {Key: "k", Blanks: []string{"abc"}, Options: []string{"abc"}},
	}
	for name, bad := range badPoints {
		t.Run("point_"+name, func(t *testing.T) {
			if _, err := NewGrammarPoint(bad); err == nil {
				t.Errorf("expected error for %s", name)
			}
		})
	}

	badCatalogs := map[string][]GrammarBookFile{
		"empty book":     {{Book: "  　\t "}},
		"empty key":      {{Book: "B", Points: []GrammarPointDef{{Lesson: 1, Blanks: []string{"(a)"}, Options: []string{"a"}}}}},
		"invalid lesson": {{Book: "B", Points: []GrammarPointDef{{Key: "k", Lesson: 0, Blanks: []string{"(a)"}, Options: []string{"a"}}}}},
		"duplicate key": {{Book: "B", Points: []GrammarPointDef{
			{Key: "k", Lesson: 1, Blanks: []string{"(a)"}, Options: []string{"a"}},
			{Key: " k ", Lesson: 2, Blanks: []string{"(b)"}, Options: []string{"b"}},
		}}},
	}
	for name, files := range badCatalogs {
		t.Run("catalog_"+name, func(t *testing.T) {
			if _, err := NewGrammarCatalog(files...); err == nil {
				t.Errorf("expected error for %s", name)
			}
		})
	}
}

func TestGrammarOptionSets(t *testing.T) {
	def := GrammarPointDef{
		Key:        "ing",
		Blanks:     []string{` is (\w+ing|busy) `},
		Options:    []string{"busy", "ready"},
		OptionSets: [][]string{{"working", "works", "worked"}, {"testing", "tests", "tested"}},
	}
	p, err := NewGrammarPoint(def)
	if err != nil {
		t.Fatal(err)
	}
	def.OptionSets[1][1] = "changed"
	for answer, want := range map[string][]string{
		"working": {"works", "worked"}, "testing": {"tests", "tested"}, "busy": {"ready"}, "resting": {"busy", "ready"},
	} {
		if got := p.Distractors(answer); !slices.Equal(got, want) {
			t.Errorf("Distractors(%s) = %v, want %v", answer, got, want)
		}
	}
	def.Options = nil
	if _, err := NewGrammarPoint(def); err != nil {
		t.Errorf("a point with option sets alone: %v", err)
	}
}

func TestGrammarCatalogMatchingAndRepeats(t *testing.T) {
	cat, err := NewGrammarCatalog(GrammarBookFile{
		Book: "Demo Book 1",
		Points: []GrammarPointDef{
			{
				Key:     "demo-01-be",
				Lesson:  1,
				Blanks:  []string{`^(This|That) `},
				Options: []string{"This", "That", "These", "Those", "Here"},
				Alike:   [][]string{{"This", "That"}},
			},
			{
				Key:     "demo-02-place",
				Lesson:  2,
				Blanks:  []string{` (here|there)\.`},
				Options: []string{"here", "there", "away", "home"},
			},
		},
	})
	if err != nil {
		t.Fatalf("NewGrammarCatalog: %v", err)
	}
	if NormalizeBookTitle("Demo　Book\t 1") != "DemoBook1" {
		t.Fatalf("unexpected normalized title: %q", NormalizeBookTitle("Demo　Book\t 1"))
	}
	if len(cat.PointsFor("DemoBook1")) != 2 {
		t.Fatalf("PointsFor missed book with spaces removed")
	}
	p, ok := cat.PointByKey("demo-01-be")
	if !ok {
		t.Fatal("PointByKey failed")
	}
	if d := p.Distractors("This"); slices.Contains(d, "That") || slices.Contains(d, "This") || len(d) != 3 {
		t.Errorf("Distractors(This) = %v", d)
	}

	c := Course{
		ID:    9,
		Title: "Demo Book 1",
		Lessons: []Lesson{
			{
				Number: 1,
				Examples: []Example{
					{Target: "This is a pen.", Meaning: "這是筆。"},
					{Target: "That is a pen.", Meaning: "這是筆。"},
				},
			},
			{
				Number: 2,
				Examples: []Example{
					{Target: "Come here.", Meaning: "來這裡。"},
				},
			},
		},
	}

	all := cat.CourseGrammar(c, 2, false)
	if len(all) != 2 || all[0].ItemKey() != "demo-01-be" || all[0].Course != 9 {
		t.Fatalf("CourseGrammar all = %+v", all)
	}
	if len(all[0].Examples) != 2 || all[0].Examples[0].Repeat || !all[0].Examples[1].Repeat {
		t.Errorf("Repeat flags = %+v", all[0].Examples)
	}
	if only2 := cat.CourseGrammar(c, 2, true); len(only2) != 1 || only2[0].Point.Key != "demo-02-place" {
		t.Errorf("CourseGrammar only=true = %+v", only2)
	}
	if (*GrammarCatalog)(nil).PointsFor("Demo Book 1") != nil {
		t.Error("nil catalog PointsFor should return nil")
	}
	if _, ok := (*GrammarCatalog)(nil).PointByKey("demo-01-be"); ok {
		t.Error("nil catalog PointByKey should return false")
	}
}
