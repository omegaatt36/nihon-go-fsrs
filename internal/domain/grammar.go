package domain

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const ItemGrammar study.ItemKind = "grammar"

const GrammarFill = "fill"

type GrammarBookFile struct {
	Book   string            `json:"book"`
	Points []GrammarPointDef `json:"points"`
}

type GrammarPointDef struct {
	Key     string     `json:"key"`
	Lesson  int        `json:"lesson"`
	Title   string     `json:"title"`
	Pattern string     `json:"pattern"`
	Note    string     `json:"note"`
	Blanks  []string   `json:"blanks"`
	Options []string   `json:"options"`
	Alike   [][]string `json:"alike,omitempty"`
}

type GrammarPoint struct {
	Key     string
	Lesson  int
	Title   string
	Pattern string
	Note    string
	blanks  []*regexp.Regexp
	Options []string
	Alike   [][]string
}

type GrammarBlank struct {
	Target  string
	Meaning string
	Before  string
	Blank   string
	After   string
	Lesson  int
	Repeat  bool
}

type CourseGrammar struct {
	Point    GrammarPoint
	Course   int64
	Examples []GrammarBlank
}

func (g CourseGrammar) ItemKey() string {
	return g.Point.Key
}

func (p GrammarPoint) Blank(ja string) (before, blank, after string, ok bool) {
	for _, re := range p.blanks {
		if m := re.FindStringSubmatchIndex(ja); m != nil && m[2] >= 0 {
			return ja[:m[2]], ja[m[2]:m[3]], ja[m[3]:], true
		}
	}
	return "", "", "", false
}

func (p GrammarPoint) BlankPatterns() []string {
	out := make([]string, len(p.blanks))
	for i, re := range p.blanks {
		out[i] = re.String()
	}
	return out
}

func (p GrammarPoint) Distractors(answer string) []string {
	skip := map[string]bool{answer: true}
	for _, group := range p.Alike {
		for _, form := range group {
			if form == answer {
				for _, other := range group {
					skip[other] = true
				}
			}
		}
	}
	var out []string
	for _, o := range p.Options {
		if !skip[o] {
			out = append(out, o)
		}
	}
	return out
}

type GrammarCatalog struct {
	books map[string][]GrammarPoint
	byKey map[string]GrammarPoint
}

func NewGrammarCatalog(files ...GrammarBookFile) (*GrammarCatalog, error) {
	gc := &GrammarCatalog{
		books: make(map[string][]GrammarPoint, len(files)),
		byKey: make(map[string]GrammarPoint),
	}
	for _, f := range files {
		book := normalizeBookTitle(f.Book)
		if book == "" {
			return nil, fmt.Errorf("grammar book title must not be empty")
		}
		for _, def := range f.Points {
			key := strings.TrimSpace(def.Key)
			if key == "" {
				return nil, fmt.Errorf("grammar book %q has point with empty key", f.Book)
			}
			if _, dup := gc.byKey[key]; dup {
				return nil, fmt.Errorf("duplicate grammar point key %q", key)
			}
			if def.Lesson < 1 {
				return nil, fmt.Errorf("grammar point %q has invalid lesson %d", key, def.Lesson)
			}
			if len(def.Blanks) == 0 {
				return nil, fmt.Errorf("grammar point %q has no blank patterns", key)
			}
			if len(def.Options) == 0 {
				return nil, fmt.Errorf("grammar point %q has no options", key)
			}
			compiled := make([]*regexp.Regexp, 0, len(def.Blanks))
			for _, pattern := range def.Blanks {
				re, err := regexp.Compile(pattern)
				if err != nil {
					return nil, fmt.Errorf("grammar point %q invalid blank regex %q: %w", key, pattern, err)
				}
				if re.NumSubexp() < 1 {
					return nil, fmt.Errorf("grammar point %q blank regex %q must contain at least one capturing group", key, pattern)
				}
				compiled = append(compiled, re)
			}
			p := GrammarPoint{
				Key:     key,
				Lesson:  def.Lesson,
				Title:   def.Title,
				Pattern: def.Pattern,
				Note:    def.Note,
				blanks:  compiled,
				Options: append([]string(nil), def.Options...),
			}
			if len(def.Alike) > 0 {
				p.Alike = make([][]string, len(def.Alike))
				for i, grp := range def.Alike {
					p.Alike[i] = append([]string(nil), grp...)
				}
			}
			gc.books[book] = append(gc.books[book], p)
			gc.byKey[key] = p
		}
	}
	return gc, nil
}

func (gc *GrammarCatalog) PointsFor(book string) []GrammarPoint {
	if gc == nil {
		return nil
	}
	return gc.books[normalizeBookTitle(book)]
}

func (gc *GrammarCatalog) PointByKey(key string) (GrammarPoint, bool) {
	if gc == nil {
		return GrammarPoint{}, false
	}
	p, ok := gc.byKey[key]
	return p, ok
}

func (gc *GrammarCatalog) CourseGrammar(c course.Course, through int, only bool) []CourseGrammar {
	points := gc.PointsFor(c.Title)
	if len(points) == 0 {
		return nil
	}
	lessons := make(map[int]course.Lesson, len(c.Lessons))
	for _, l := range c.Lessons {
		lessons[l.Number] = l
	}
	var out []CourseGrammar
	for _, p := range points {
		if p.Lesson > through || (only && p.Lesson != through) {
			continue
		}
		g := CourseGrammar{Point: p, Course: c.ID}
		seen := map[string]bool{}
		frames := map[string]bool{}
		for _, e := range lessons[p.Lesson].Examples {
			target, meaning := strings.TrimSpace(e.Target), strings.TrimSpace(e.Meaning)
			if target == "" || meaning == "" || seen[target] {
				continue
			}
			if before, blank, after, ok := p.Blank(target); ok {
				seen[target] = true
				frame := before + "\x00" + after + "\x00" + meaning
				g.Examples = append(g.Examples, GrammarBlank{
					Target: target, Meaning: meaning, Before: before, Blank: blank, After: after, Lesson: p.Lesson, Repeat: frames[frame],
				})
				frames[frame] = true
			}
		}
		if len(g.Examples) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func normalizeBookTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '　' || r == '\t' {
			return -1
		}
		return r
	}, s)
}
