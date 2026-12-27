package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type GrammarText struct {
	Title      string
	Meaning    string
	Connection string
}

type OpenGrammarDef struct {
	Key     string
	Level   JLPTLevel
	Pattern string
	EN      GrammarText
	ZH      GrammarText
	Blanks  []string
	Options []string
	Alike   [][]string
	Before  []string
	Skip    string
}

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

type GrammarExampleSet struct {
	Key      string           `json:"key"`
	Examples []GrammarExample `json:"examples"`
}

type OpenGrammarPoint struct {
	Def      OpenGrammarDef
	point    GrammarPoint
	Examples []GrammarExample
}

type OpenGrammar struct {
	points []OpenGrammarPoint
}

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

func (og *OpenGrammar) Points() []OpenGrammarPoint {
	if og == nil {
		return nil
	}
	return og.points
}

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

func (p OpenGrammarPoint) Blank(ja string) (before, blank, after string, ok bool) {
	return p.point.Blank(ja)
}

func (p OpenGrammarPoint) HasOption(form string) bool {
	return slices.Contains(p.Def.Options, form)
}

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
