package main

import (
	_ "embed"
	"slices"
	"strings"
	"sync"
)

//go:embed dictionary/words.tsv
var dictionaryWords string

//go:embed dictionary/irregular.tsv
var dictionaryIrregular string

type dictionaryEntry struct {
	word    string
	ipa     string
	meaning string
}

func (e dictionaryEntry) isPart(parts string) bool {
	return e.meaning == "" || slices.ContainsFunc(strings.Split(parts, "|"), func(p string) bool { return strings.Contains(e.meaning, "["+p+"]") })
}

type englishDictionary struct {
	entries   map[string]dictionaryEntry
	irregular map[string]string
}

var openDictionary = sync.OnceValue(func() englishDictionary {
	d := englishDictionary{make(map[string]dictionaryEntry, 1<<16), make(map[string]string, 1<<12)}
	for line := range strings.Lines(dictionaryWords) {
		fields := strings.SplitN(strings.TrimSuffix(line, "\n"), "\t", 3)
		d.entries[strings.ToLower(fields[0])] = dictionaryEntry{fields[0], fields[1], fields[2]}
	}
	for line := range strings.Lines(dictionaryIrregular) {
		form, base, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		d.irregular[form] = base
	}
	return d
})

type suffixRule struct {
	suffix, ending, parts string
}

var inflections = []suffixRule{
	{"ies", "y", "名|動"},
	{"s", "", "名|動"},
	{"es", "", "名|動"},
	{"ied", "y", "動"},
	{"ed", "e", "動"},
	{"ed", "", "動"},
	{"ing", "e", "動"},
	{"ing", "", "動"},
}

var derivations = []suffixRule{
	{"ier", "y", "形|副"},
	{"er", "e", "形|副"},
	{"er", "", "形|副"},
	{"iest", "y", "形|副"},
	{"est", "e", "形|副"},
	{"est", "", "形|副"},
	{"ily", "y", "形"},
	{"ly", "", "形"},
	{"ly", "le", "形"},
}

const minStem = 2

func (d englishDictionary) bases(word string, rules []suffixRule) []dictionaryEntry {
	var out []dictionaryEntry
	add := func(base, parts string) {
		e, ok := d.entries[base]
		if ok && base != word && e.isPart(parts) && !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	for _, rule := range rules {
		stem, ok := strings.CutSuffix(word, rule.suffix)
		if !ok || len(stem) < minStem {
			continue
		}
		add(stem+rule.ending, rule.parts)
		if last := len(stem) - 1; rule.ending == "" && last > 1 && stem[last] == stem[last-1] {
			add(stem[:last], rule.parts)
		}
	}
	return out
}

func explained(entries []dictionaryEntry) []dictionaryEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e dictionaryEntry) bool { return e.meaning == "" })
}

func (d englishDictionary) inflected(word string) []dictionaryEntry {
	if base, ok := d.irregular[word]; ok {
		return []dictionaryEntry{d.entries[base]}
	}
	bases := d.bases(word, inflections)
	if known := explained(bases); len(known) > 0 {
		bases = known
	}
	return bases[:min(len(bases), 1)]
}

func (d englishDictionary) exact(word string) (entry dictionaryEntry, first, ok bool) {
	entry, ok = d.entries[word]
	return entry, d.irregular[word] == "" && !strings.HasSuffix(word, "s"), ok
}

func (d englishDictionary) lookUp(word string) []dictionaryEntry {
	found := d.inflected(word)
	if exact, first, ok := d.exact(word); ok && first {
		found = slices.Insert(found, 0, exact)
	} else if ok {
		found = append(found, exact)
	}
	if known := explained(found); len(known) > 0 {
		return known
	}
	if known := explained(d.bases(word, derivations)); len(known) > 0 {
		return known[:1]
	}
	return found[:min(len(found), 1)]
}

func (d englishDictionary) baseWords(word string) []string {
	var out []string
	for _, e := range d.inflected(word) {
		out = append(out, e.word)
	}
	return out
}
