package domain

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func loadSampleGrammar(t *testing.T) (course.Course, *course.GrammarCatalog) {
	t.Helper()
	cat, err := course.NewGrammarCatalog(testSampleGrammarBook())
	if err != nil {
		t.Fatal(err)
	}
	return testSampleCourse(NewVocabIndex(testFixtureWords())), cat
}

func TestGrammarPointsCoverSampleBook(t *testing.T) {
	c, cat := loadSampleGrammar(t)
	points := cat.PointsFor(c.Title)
	if len(points) == 0 {
		t.Fatalf("no grammar points for %q", c.Title)
	}
	grammar := cat.CourseGrammar(c, 3, false)
	byKey := map[string]course.CourseGrammar{}
	for _, g := range grammar {
		byKey[g.ItemKey()] = g
	}
	seen := map[string]bool{}
	for _, p := range points {
		if seen[p.Key] {
			t.Errorf("key %s repeats", p.Key)
		}
		seen[p.Key] = true
		g, ok := byKey[p.Key]
		if !ok || len(g.Examples) < 2 {
			t.Errorf("%s: want at least two lesson %d sentences, got %d", p.Key, p.Lesson, len(g.Examples))
			continue
		}
		for _, e := range g.Examples {
			if e.Before+e.Blank+e.After != e.Target || e.Lesson != p.Lesson || g.Course != 7 {
				t.Errorf("%s: blank of %q splits badly: %q|%q|%q", p.Key, e.Target, e.Before, e.Blank, e.After)
			}
			if !slices.Contains(p.Options, e.Blank) {
				t.Errorf("%s: blank %q of %q is not among the options", p.Key, e.Blank, e.Target)
			}
			if d := p.Distractors(e.Blank); len(d) < 3 {
				t.Errorf("%s: only %d distractors for %q", p.Key, len(d), e.Blank)
			}
		}
	}
}

func TestGrammarScopeAndLookup(t *testing.T) {
	c, cat := loadSampleGrammar(t)
	for _, g := range cat.CourseGrammar(c, 2, false) {
		if g.Point.Lesson > 2 {
			t.Errorf("CourseGrammar(2) includes lesson %d", g.Point.Lesson)
		}
	}
	for _, g := range cat.CourseGrammar(c, 3, true) {
		if g.Point.Lesson != 3 {
			t.Errorf("CourseGrammar(3, only) includes lesson %d", g.Point.Lesson)
		}
	}
	if p, ok := cat.PointByKey("sample-03-koko"); !ok || p.Lesson != 3 {
		t.Errorf("PointByKey = %v, %v", p.Key, ok)
	}
	if got := cat.CourseGrammar(course.Course{Title: "another book"}, 3, false); got != nil {
		t.Errorf("another book has grammar %v", got)
	}
	if cat.PointsFor("SampleJapanese1") == nil {
		t.Error("title without spaces finds nothing")
	}
}

func TestGrammarAlikeFormsNeverDistract(t *testing.T) {
	_, cat := loadSampleGrammar(t)
	p, _ := cat.PointByKey("sample-02-kore")
	if d := p.Distractors("それ"); slices.Contains(d, "あれ") || slices.Contains(d, "それ") {
		t.Errorf("Distractors(それ) = %v", d)
	}
	if d := p.Distractors("これ"); !slices.Contains(d, "それ") || !slices.Contains(d, "あれ") {
		t.Errorf("Distractors(これ) = %v", d)
	}
}

func TestGrammarMarksRepeatedFrames(t *testing.T) {
	c, cat := loadSampleGrammar(t)
	var repeats []string
	for _, g := range cat.CourseGrammar(c, 3, false) {
		frames := map[string]string{}
		for _, e := range g.Examples {
			frame := e.Before + "|" + e.After + "|" + e.Meaning
			first, seen := frames[frame]
			if e.Repeat != seen {
				t.Errorf("%s: %q Repeat = %v, want %v (first %q)", g.Point.Key, e.Target, e.Repeat, seen, first)
			}
			if !seen {
				frames[frame] = e.Target
			}
			if e.Repeat {
				repeats = append(repeats, e.Target)
			}
		}
	}
	if !slices.Contains(repeats, "あれは何ですか。") {
		t.Errorf("repeats = %v, want あれは何ですか。 after それは何ですか。", repeats)
	}
}
