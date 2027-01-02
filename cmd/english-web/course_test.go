package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestWorkEnglishCanBeDrilled(t *testing.T) {
	parsed, err := course.Parse(bytes.NewReader(workEnglish), englishForMandarin.CourseRules)
	if err != nil {
		t.Fatal(err)
	}
	words, meanings, sentences, translations := map[string]int{}, map[string]string{}, map[string]int{}, map[string]string{}
	for _, l := range parsed.Lessons {
		if len(l.Words) < 10 || len(l.Examples) < 10 || len(l.Dialogue) < 4 {
			t.Errorf("lesson %d has %d words, %d examples and %d dialogue lines", l.Lesson, len(l.Words), len(l.Examples), len(l.Dialogue))
		}
		for _, w := range l.Words {
			if w.Reading == "" || w.Meaning == "" || w.POS == "" {
				t.Errorf("lesson %d: %q lacks its IPA, meaning or part of speech", l.Lesson, w.Target)
			}
			if first, taken := words[strings.ToLower(w.Target)]; taken {
				t.Errorf("lesson %d repeats %q of lesson %d", l.Lesson, w.Target, first)
			}
			if other, taken := meanings[w.Meaning]; taken {
				t.Errorf("%q and %q share the meaning %q, so a question has two right answers", w.Target, other, w.Meaning)
			}
			words[strings.ToLower(w.Target)], meanings[w.Meaning] = l.Lesson, w.Target
		}
		for _, e := range l.Examples {
			if first, taken := sentences[e.Target]; taken {
				t.Errorf("lesson %d repeats the sentence %q of lesson %d", l.Lesson, e.Target, first)
			}
			if other, taken := translations[e.Meaning]; taken {
				t.Errorf("%q and %q share the translation %q", e.Target, other, e.Meaning)
			}
			sentences[e.Target], translations[e.Meaning] = l.Lesson, e.Target
		}
	}
}

func TestWorkEnglishAtStartup(t *testing.T) {
	const userID = 5
	own := course.Course{Title: "My course", Lessons: []course.Lesson{{Number: 1}}}
	old := course.Course{Title: "Work English", Lessons: []course.Lesson{{Number: 1}, {Number: 2}}}
	for _, tt := range []struct {
		name    string
		has     []course.Course
		want    []string
		lessons int
	}{
		{"new account", nil, []string{"Work English"}, 20},
		{"earlier copy", []course.Course{old, own}, []string{"My course", "Work English"}, 20},
		{"deleted, with a course of their own", []course.Course{own}, []string{"My course"}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store, err := sqlite.Open(t.Context(), ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			for _, c := range tt.has {
				id, err := store.SaveCourse(t.Context(), userID, c, true)
				if err != nil {
					t.Fatal(err)
				}
				if c.Title == old.Title {
					if ok, err := store.SetCurrentLesson(t.Context(), userID, id, 2); err != nil || !ok {
						t.Fatalf("SetCurrentLesson = %v, %v", ok, err)
					}
				}
			}
			if err := importWorkEnglish(t.Context(), store, &domain.Catalog{}, userID); err != nil {
				t.Fatal(err)
			}
			courses, err := store.Courses(t.Context(), userID)
			if err != nil {
				t.Fatal(err)
			}
			var titles []string
			for _, c := range courses {
				titles = append(titles, c.Title)
				if c.Title == "Work English" && c.Lessons != tt.lessons {
					t.Errorf("the course has %d lessons, want %d", c.Lessons, tt.lessons)
				}
				if c.Title == "Work English" && len(tt.has) > 0 && c.CurrentLesson != 2 {
					t.Errorf("the update moved the learner to lesson %d, want 2", c.CurrentLesson)
				}
			}
			slices.Sort(titles)
			if !slices.Equal(titles, tt.want) {
				t.Errorf("courses = %q, want %q", titles, tt.want)
			}
		})
	}
}

func TestWorkEnglishHasWordOrderInEveryLesson(t *testing.T) {
	parsed, err := course.Parse(bytes.NewReader(workEnglish), englishForMandarin.CourseRules)
	if err != nil {
		t.Fatal(err)
	}
	c := (&domain.Catalog{}).BuildCourse(parsed)
	cut := englishParts(nil, nil, nil, nil).Textbook.Cut
	for _, l := range c.Lessons {
		if got, all := len(cut(c, l.Number, true)), len(l.Examples); got < all*3/4 {
			t.Errorf("lesson %d: only %d of %d sentences suit the word-order drill", l.Number, got, all)
		}
	}
}

func TestWorkEnglishHasFillInsInEveryLesson(t *testing.T) {
	parsed, err := course.Parse(bytes.NewReader(workEnglish), englishForMandarin.CourseRules)
	if err != nil {
		t.Fatal(err)
	}
	c := (&domain.Catalog{}).BuildCourse(parsed)
	book := drill.NewClozeBook(c, englishParts(nil, nil, nil, nil).Textbook.Forms)
	for _, l := range c.Lessons {
		items := book.Items(l.Number, true)
		if len(items) < len(l.Entries)/2 {
			t.Errorf("lesson %d: only %d of %d words can be filled in", l.Number, len(items), len(l.Entries))
		}
		for _, item := range items {
			q, ok := book.Ask(item)
			if !ok || len(q.Options) != drill.OptionCount || !slices.Contains(q.Options, q.Gap.Blank) {
				t.Errorf("lesson %d: %q asks %+v (%v)", l.Number, item.Text, q, ok)
			}
		}
	}
}

func TestWorkEnglishGrammarCanBeAsked(t *testing.T) {
	parsed, err := course.Parse(bytes.NewReader(workEnglish), englishForMandarin.CourseRules)
	if err != nil {
		t.Fatal(err)
	}
	grammar, err := workEnglishGrammar()
	if err != nil {
		t.Fatal(err)
	}
	c := (&domain.Catalog{}).BuildCourse(parsed)
	asked := 0
	for _, l := range c.Lessons {
		points := grammar.CourseGrammar(c, l.Number, true)
		if len(points) < 2 {
			t.Errorf("lesson %d has %d grammar points, want 2", l.Number, len(points))
		}
		asked += len(points)
		for _, g := range points {
			p := g.Point
			if p.Title == "" || p.Pattern == "" || p.Note == "" {
				t.Errorf("%s lacks its title, pattern or note", p.Key)
			}
			if patterns := len(p.BlankPatterns()); len(g.Examples) != patterns {
				t.Errorf("%s: %d sentences for %d blanks", p.Key, len(g.Examples), patterns)
			}
			for _, e := range g.Examples {
				if options := p.OptionsFor(e.Blank); !slices.Contains(options, e.Blank) || len(p.Distractors(e.Blank)) < drill.DistractorCount {
					t.Errorf("%s: %q chooses among %q", p.Key, e.Blank, options)
				}
				if slices.Contains(strings.Fields(p.Title), e.Blank) {
					t.Errorf("%s: the title %q gives %q away", p.Key, p.Title, e.Blank)
				}
			}
		}
	}
	if all := grammar.PointsFor(parsed.Book); asked != len(all) {
		t.Errorf("%d of %d points have a sentence", asked, len(all))
	}
}
