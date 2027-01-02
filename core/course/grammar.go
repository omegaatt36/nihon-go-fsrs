package course

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

type GrammarBookFile struct {
	Book   string            `json:"book"`
	Points []GrammarPointDef `json:"points"`
}

type GrammarPointDef struct {
	Key     string   `json:"key"`
	Lesson  int      `json:"lesson"`
	Title   string   `json:"title"`
	Pattern string   `json:"pattern"`
	Note    string   `json:"note"`
	Blanks  []string `json:"blanks"`
	Options []string `json:"options,omitempty"`
	// OptionSets is for a point that blanks a different word in each sentence: a blank chooses
	// among the set that holds it, and among Options when none does.
	OptionSets [][]string `json:"option_sets,omitempty"`
	Alike      [][]string `json:"alike,omitempty"`
}

type GrammarPoint struct {
	Key     string
	Lesson  int
	Title   string
	Pattern string
	Note    string
	blanks  []*regexp.Regexp
	Options []string
	Sets    [][]string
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

func (p GrammarPoint) Blank(target string) (before, blank, after string, ok bool) {
	for _, re := range p.blanks {
		if m := re.FindStringSubmatchIndex(target); m != nil && m[2] >= 0 {
			return target[:m[2]], target[m[2]:m[3]], target[m[3]:], true
		}
	}
	return "", "", "", false
}

func (p GrammarPoint) BlankExamples(examples []Example) []GrammarBlank {
	var out []GrammarBlank
	seen := map[string]bool{}
	frames := map[string]bool{}
	for _, e := range examples {
		target, meaning := strings.TrimSpace(e.Target), strings.TrimSpace(e.Meaning)
		if target == "" || meaning == "" || seen[target] {
			continue
		}
		before, blank, after, ok := p.Blank(target)
		if !ok {
			continue
		}
		seen[target] = true
		frame := before + "\x00" + after + "\x00" + meaning
		out = append(out, GrammarBlank{
			Target: target, Meaning: meaning, Before: before, Blank: blank, After: after, Lesson: p.Lesson, Repeat: frames[frame],
		})
		frames[frame] = true
	}
	return out
}

func (p GrammarPoint) BlankPatterns() []string {
	out := make([]string, len(p.blanks))
	for i, re := range p.blanks {
		out[i] = re.String()
	}
	return out
}

// OptionsFor lists the options of a blank, the right one included when the point has it.
func (p GrammarPoint) OptionsFor(answer string) []string {
	for _, set := range p.Sets {
		if slices.Contains(set, answer) {
			return set
		}
	}
	return p.Options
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
	for _, o := range p.OptionsFor(answer) {
		if !skip[o] {
			out = append(out, o)
		}
	}
	return out
}

func NewGrammarPoint(def GrammarPointDef) (GrammarPoint, error) {
	key := strings.TrimSpace(def.Key)
	if key == "" {
		return GrammarPoint{}, fmt.Errorf("grammar point has empty key")
	}
	if len(def.Blanks) == 0 {
		return GrammarPoint{}, fmt.Errorf("grammar point %q has no blank patterns", key)
	}
	if len(def.Options) == 0 && len(def.OptionSets) == 0 {
		return GrammarPoint{}, fmt.Errorf("grammar point %q has no options", key)
	}
	compiled := make([]*regexp.Regexp, 0, len(def.Blanks))
	for _, pattern := range def.Blanks {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return GrammarPoint{}, fmt.Errorf("grammar point %q invalid blank regex %q: %w", key, pattern, err)
		}
		if re.NumSubexp() < 1 {
			return GrammarPoint{}, fmt.Errorf("grammar point %q blank regex %q must contain at least one capturing group", key, pattern)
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
	p.Sets, p.Alike = cloneGroups(def.OptionSets), cloneGroups(def.Alike)
	return p, nil
}

func cloneGroups(groups [][]string) [][]string {
	if len(groups) == 0 {
		return nil
	}
	out := make([][]string, len(groups))
	for i, group := range groups {
		out[i] = slices.Clone(group)
	}
	return out
}

func ParseGrammarFile(r io.Reader) (GrammarBookFile, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return GrammarBookFile{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if len(raw) > MaxBytes {
		return GrammarBookFile{}, fmt.Errorf("%w: the grammar file is larger than %d bytes", ErrInvalid, MaxBytes)
	}
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.DisallowUnknownFields()
	var file GrammarBookFile
	if err := dec.Decode(&file); err != nil {
		return GrammarBookFile{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return GrammarBookFile{}, fmt.Errorf("%w: trailing data after the JSON value", ErrInvalid)
	}
	return file, nil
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
		book := NormalizeBookTitle(f.Book)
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
			p, err := NewGrammarPoint(def)
			if err != nil {
				return nil, err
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
	return gc.books[NormalizeBookTitle(book)]
}

func (gc *GrammarCatalog) PointByKey(key string) (GrammarPoint, bool) {
	if gc == nil {
		return GrammarPoint{}, false
	}
	p, ok := gc.byKey[key]
	return p, ok
}

func (gc *GrammarCatalog) CourseGrammar(c Course, through int, only bool) []CourseGrammar {
	points := gc.PointsFor(c.Title)
	if len(points) == 0 {
		return nil
	}
	lessons := make(map[int]Lesson, len(c.Lessons))
	for _, l := range c.Lessons {
		lessons[l.Number] = l
	}
	var out []CourseGrammar
	for _, p := range points {
		if p.Lesson > through || (only && p.Lesson != through) {
			continue
		}
		g := CourseGrammar{Point: p, Course: c.ID, Examples: p.BlankExamples(lessons[p.Lesson].Examples)}
		if len(g.Examples) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func NormalizeBookTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '　' || r == '\t' {
			return -1
		}
		return r
	}, s)
}
