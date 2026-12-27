package course

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// GrammarBookFile is the JSON shape of one textbook's grammar rule pack under
// <data-dir>/grammar/*.json.
type GrammarBookFile struct {
	Book   string            `json:"book"`
	Points []GrammarPointDef `json:"points"`
}

// GrammarPointDef defines one serialized grammar point before regex compilation.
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

// GrammarPoint is one grammar point of a textbook lesson: a short explanation
// and how to find and blank it in the lesson's own example sentences.
type GrammarPoint struct {
	// Key is the point's progress key; it never changes once published.
	Key    string
	Lesson int
	// Title names the point; Pattern shows its shape.
	Title   string
	Pattern string
	Note    string
	// blanks find the point in a sentence: the first match's first group is
	// the blank.
	blanks []*regexp.Regexp
	// Options are the forms a blank chooses among, the right one included.
	Options []string
	// Alike lists forms a translation cannot tell apart; one never stands as a
	// distractor for another in the same group.
	Alike [][]string
}

// GrammarBlank is a sentence with the point's form cut out.
type GrammarBlank struct {
	Target  string
	Meaning string
	Before  string
	Blank   string
	After   string
	Lesson  int
	// Repeat marks a sentence that blanks to an earlier one's frame with the
	// same translation. The drill asks only the earlier one, and accepts either
	// blank for it.
	Repeat bool
}

// CourseGrammar is a grammar point with the sentences of one course that use it.
type CourseGrammar struct {
	Point    GrammarPoint
	Course   int64
	Examples []GrammarBlank
}

// ItemKey returns the point's progress key.
func (g CourseGrammar) ItemKey() string {
	return g.Point.Key
}

// Blank finds the point in sentence target, returning the text before, the
// blank and the text after. ok is false when the point does not occur in it.
func (p GrammarPoint) Blank(target string) (before, blank, after string, ok bool) {
	for _, re := range p.blanks {
		if m := re.FindStringSubmatchIndex(target); m != nil && m[2] >= 0 {
			return target[:m[2]], target[m[2]:m[3]], target[m[3]:], true
		}
	}
	return "", "", "", false
}

// BlankPatterns returns the source regex strings of p's blank matchers.
func (p GrammarPoint) BlankPatterns() []string {
	out := make([]string, len(p.blanks))
	for i, re := range p.blanks {
		out[i] = re.String()
	}
	return out
}

// Distractors returns the forms that may stand beside answer as wrong choices:
// every option except answer and those a translation cannot tell from it.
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

// NewGrammarPoint validates and compiles def without requiring a lesson number,
// so textbook-free grammar sets can reuse the same blank and distractor logic.
func NewGrammarPoint(def GrammarPointDef) (GrammarPoint, error) {
	key := strings.TrimSpace(def.Key)
	if key == "" {
		return GrammarPoint{}, fmt.Errorf("grammar point has empty key")
	}
	if len(def.Blanks) == 0 {
		return GrammarPoint{}, fmt.Errorf("grammar point %q has no blank patterns", key)
	}
	if len(def.Options) == 0 {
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
	if len(def.Alike) > 0 {
		p.Alike = make([][]string, len(def.Alike))
		for i, grp := range def.Alike {
			p.Alike[i] = append([]string(nil), grp...)
		}
	}
	return p, nil
}

// ParseGrammarFile strictly decodes one textbook grammar JSON file, rejecting
// oversized inputs, unknown fields and trailing JSON values.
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

// GrammarCatalog holds compiled textbook grammar rules loaded from external
// data packs. A nil *GrammarCatalog is safe to query and returns no rules.
type GrammarCatalog struct {
	books map[string][]GrammarPoint
	byKey map[string]GrammarPoint
}

// NewGrammarCatalog validates and compiles one or more grammar book files into
// an immutable lookup catalog.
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

// PointsFor returns the grammar points loaded for a textbook, matched by title
// with spaces ignored, or nil when none exist.
func (gc *GrammarCatalog) PointsFor(book string) []GrammarPoint {
	if gc == nil {
		return nil
	}
	return gc.books[NormalizeBookTitle(book)]
}

// PointByKey finds a point of any book by its key.
func (gc *GrammarCatalog) PointByKey(key string) (GrammarPoint, bool) {
	if gc == nil {
		return GrammarPoint{}, false
	}
	p, ok := gc.byKey[key]
	return p, ok
}

// CourseGrammar returns the course's grammar points for every lesson up to
// through, or that lesson alone when only is set, each with the lesson's
// translated example sentences that use it.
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

// NormalizeBookTitle strips ASCII spaces, full-width spaces and tabs so a
// grammar pack still matches a course title with spacing differences.
func NormalizeBookTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '　' || r == '\t' {
			return -1
		}
		return r
	}, s)
}
