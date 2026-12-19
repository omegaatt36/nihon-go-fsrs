package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// GrammarText is one language's explanation of an open grammar point in the
// fixed format the app shows after every answer.
type GrammarText struct {
	Title      string
	Meaning    string
	Connection string
}

// OpenGrammarDef is a textbook-free grammar point written for this project.
// Its explanations are original; its example sentences come from a data pack
// (grammar-examples.json), so every sentence keeps its own source and licence.
type OpenGrammarDef struct {
	// Key is the point's progress key; it never changes once published.
	Key   string
	Level JLPTLevel
	// Pattern shows the point's shape, such as "N + です".
	Pattern string
	EN      GrammarText
	ZH      GrammarText
	// Blanks find the point in a sentence: the first match's first group is the
	// blank, as in GrammarPointDef.
	Blanks []string
	// Options are the forms a blank chooses among; points that share a frame
	// share options so each point's form is a distractor for the others.
	Options []string
	Alike   [][]string
	// Before lists the part of speech the word just before the blank may have
	// ("動詞", or "名詞/一般" to also fix the subclass). The pack generator uses it
	// to reject sentences the blank regex matches by accident.
	Before []string
	// Skip rejects sentences whose text matches it, for the pack generator.
	Skip string
}

// GrammarExample is one example sentence a data pack supplies for an open
// grammar point, with the IDs and authors its licence asks to credit.
type GrammarExample struct {
	JA       string `json:"ja"`
	EN       string `json:"en,omitempty"`
	ZH       string `json:"zh,omitempty"`
	Source   string `json:"source"`
	License  string `json:"license"`
	ID       int    `json:"id"`
	Author   string `json:"author,omitempty"`
	ENID     int    `json:"en_id,omitempty"`
	ENAuthor string `json:"en_author,omitempty"`
	ZHID     int    `json:"zh_id,omitempty"`
	ZHAuthor string `json:"zh_author,omitempty"`
}

// GrammarExampleSet is the JSON shape of one point's sentences in
// <data-dir>/grammar-examples.json.
type GrammarExampleSet struct {
	Key      string           `json:"key"`
	Examples []GrammarExample `json:"examples"`
}

// OpenGrammarPoint is a compiled open grammar point with the pack sentences
// that use it.
type OpenGrammarPoint struct {
	Def      OpenGrammarDef
	point    GrammarPoint
	Examples []GrammarExample
}

// OpenGrammar holds the textbook-free grammar points. A nil *OpenGrammar is
// safe to query and returns no points.
type OpenGrammar struct {
	points []OpenGrammarPoint
}

// NewOpenGrammar compiles defs and attaches each set's sentences to the point
// with its key. Sentences the point cannot blank, or whose blank is not one of
// its options, are dropped, and so are sets for keys no def has, so an older
// pack keeps loading after a point is withdrawn.
func NewOpenGrammar(defs []OpenGrammarDef, sets []GrammarExampleSet) (*OpenGrammar, error) {
	og := &OpenGrammar{points: make([]OpenGrammarPoint, 0, len(defs))}
	index := make(map[string]int, len(defs))
	for _, def := range defs {
		p, err := compileOpenGrammar(def)
		if err != nil {
			return nil, err
		}
		if _, dup := index[p.Key]; dup {
			return nil, fmt.Errorf("duplicate open grammar point key %q", p.Key)
		}
		index[p.Key] = len(og.points)
		og.points = append(og.points, OpenGrammarPoint{Def: def, point: p})
	}
	for _, set := range sets {
		i, ok := index[strings.TrimSpace(set.Key)]
		if !ok {
			continue
		}
		op := &og.points[i]
		for _, e := range set.Examples {
			e.JA = strings.TrimSpace(e.JA)
			e.EN = strings.TrimSpace(e.EN)
			e.ZH = strings.TrimSpace(e.ZH)
			if e.JA == "" || (e.EN == "" && e.ZH == "") {
				continue
			}
			if _, blank, _, ok := op.point.Blank(e.JA); !ok || !op.HasOption(blank) {
				continue
			}
			op.Examples = append(op.Examples, e)
		}
	}
	return og, nil
}

func compileOpenGrammar(def OpenGrammarDef) (GrammarPoint, error) {
	key := strings.TrimSpace(def.Key)
	if key == "" {
		return GrammarPoint{}, fmt.Errorf("open grammar point has an empty key")
	}
	if len(def.Blanks) == 0 || len(def.Options) == 0 {
		return GrammarPoint{}, fmt.Errorf("open grammar point %q needs blank patterns and options", key)
	}
	if def.EN.Title == "" || def.ZH.Title == "" {
		return GrammarPoint{}, fmt.Errorf("open grammar point %q needs an English and a Chinese title", key)
	}
	p := GrammarPoint{Key: key, Pattern: def.Pattern, Options: def.Options, Alike: def.Alike}
	for _, pattern := range def.Blanks {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return GrammarPoint{}, fmt.Errorf("open grammar point %q invalid blank regex %q: %w", key, pattern, err)
		}
		if re.NumSubexp() < 1 {
			return GrammarPoint{}, fmt.Errorf("open grammar point %q blank regex %q must contain a capturing group", key, pattern)
		}
		p.blanks = append(p.blanks, re)
	}
	if def.Skip != "" {
		if _, err := regexp.Compile(def.Skip); err != nil {
			return GrammarPoint{}, fmt.Errorf("open grammar point %q invalid skip regex %q: %w", key, def.Skip, err)
		}
	}
	return p, nil
}

// Points returns every compiled point, with or without sentences.
func (og *OpenGrammar) Points() []OpenGrammarPoint {
	if og == nil {
		return nil
	}
	return og.points
}

// Title returns the title of the point with key, in Traditional Chinese
// unless locale is "en".
func (og *OpenGrammar) Title(key, locale string) (string, bool) {
	if og == nil {
		return "", false
	}
	for _, op := range og.points {
		if op.Def.Key != key {
			continue
		}
		if locale == "en" {
			return op.Def.EN.Title, true
		}
		return op.Def.ZH.Title, true
	}
	return "", false
}

// Blank finds the point in sentence ja like GrammarPoint.Blank.
func (p OpenGrammarPoint) Blank(ja string) (before, blank, after string, ok bool) {
	return p.point.Blank(ja)
}

// HasOption reports whether form is one of the point's options.
func (p OpenGrammarPoint) HasOption(form string) bool {
	for _, o := range p.Def.Options {
		if o == form {
			return true
		}
	}
	return false
}

// Grammar returns the points that have sentences as drill items, explained in
// locale ("en" or "zh-TW") and with each sentence's translation in that
// language, falling back to the other one. Open points belong to no course or
// lesson, so both stay zero.
func (og *OpenGrammar) Grammar(locale string) []CourseGrammar {
	if og == nil {
		return nil
	}
	var out []CourseGrammar
	for _, op := range og.points {
		if len(op.Examples) == 0 {
			continue
		}
		text := op.Def.ZH
		if locale == "en" {
			text = op.Def.EN
		}
		p := op.point
		p.Title = text.Title
		p.Note = strings.TrimSpace(text.Meaning + " " + text.Connection)
		g := CourseGrammar{Point: p}
		seen := map[string]bool{}
		frames := map[string]bool{}
		for _, e := range op.Examples {
			before, blank, after, ok := p.Blank(e.JA)
			if !ok || seen[e.JA] {
				continue
			}
			seen[e.JA] = true
			tr := e.ZH
			if locale == "en" || tr == "" {
				tr = e.EN
			}
			if tr == "" {
				tr = e.ZH
			}
			frame := before + "\x00" + after + "\x00" + tr
			g.Examples = append(g.Examples, GrammarBlank{
				Target: e.JA, Meaning: tr, Before: before, Blank: blank, After: after, Repeat: frames[frame],
			})
			frames[frame] = true
		}
		out = append(out, g)
	}
	return out
}
