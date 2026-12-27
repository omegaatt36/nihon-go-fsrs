package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

// VocabMatch summarizes whether a course word matches a Data Pack words.json entry.
type VocabMatch struct {
	Matched  bool
	Kanji    string
	Kana     string
	Level    string
	Simple   string
	HasAudio bool
}

type vocabEntry struct {
	Kanji  string   `json:"Kanji"`
	Kana   string   `json:"Kana"`
	Simple string   `json:"Simple"`
	Level  string   `json:"Level"`
	Alts   []string `json:"Alts"`
	Audio  string   `json:"Audio"`
}

// VocabCatalog indexes a Data Pack's words.json for read-only match previews.
type VocabCatalog struct {
	entries    []vocabEntry
	bySpelling map[string][]int
	byKana     map[string][]int
}

// LoadVocabDir reads <dataDir>/words.json. An empty dataDir returns (nil, nil).
func LoadVocabDir(dataDir string) (*VocabCatalog, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, nil
	}
	path := filepath.Join(dataDir, "words.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var entries []vocabEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	cat := &VocabCatalog{
		entries:    entries,
		bySpelling: make(map[string][]int, len(entries)),
		byKana:     make(map[string][]int, len(entries)),
	}
	for i, e := range entries {
		if e.Kanji != "" {
			cat.bySpelling[e.Kanji] = append(cat.bySpelling[e.Kanji], i)
		}
		for _, alt := range e.Alts {
			if alt != "" {
				cat.bySpelling[alt] = append(cat.bySpelling[alt], i)
			}
		}
		if k := foldKana(e.Kana); k != "" {
			cat.byKana[k] = append(cat.byKana[k], i)
		}
	}
	return cat, nil
}

// Count returns the number of indexed Data Pack entries.
func (v *VocabCatalog) Count() int {
	if v == nil {
		return 0
	}
	return len(v.entries)
}

// Lookup matches a textbook word against the indexed Data Pack entries.
func (v *VocabCatalog) Lookup(target, reading string) VocabMatch {
	if v == nil {
		return VocabMatch{}
	}
	target = strings.TrimSpace(target)
	reading = strings.TrimSpace(reading)
	folded := foldKana(reading)
	written := target
	if written == "" {
		written = folded
	}
	if hits := v.bySpelling[written]; len(hits) > 0 {
		if len(hits) == 1 {
			return toVocabMatch(v.entries[hits[0]])
		}
		var narrowed []int
		for _, i := range hits {
			if folded != "" && foldKana(v.entries[i].Kana) == folded {
				narrowed = append(narrowed, i)
			}
		}
		if len(narrowed) == 1 {
			return toVocabMatch(v.entries[narrowed[0]])
		}
		return VocabMatch{}
	}
	if folded == "" && jpcourse.IsPureKana(target) {
		folded = foldKana(target)
	}
	if folded == "" {
		return VocabMatch{}
	}
	if hits := v.byKana[folded]; len(hits) == 1 && sharesKanji(target, v.entries[hits[0]]) {
		return toVocabMatch(v.entries[hits[0]])
	}
	return VocabMatch{}
}

func toVocabMatch(e vocabEntry) VocabMatch {
	return VocabMatch{
		Matched:  true,
		Kanji:    e.Kanji,
		Kana:     e.Kana,
		Level:    e.Level,
		Simple:   e.Simple,
		HasAudio: strings.TrimSpace(e.Audio) != "",
	}
}

func foldKana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 'ァ' + 'ぁ'
		}
		return r
	}, s)
}

func sharesKanji(word string, e vocabEntry) bool {
	spellings := append([]string{e.Kanji}, e.Alts...)
	if !strings.ContainsFunc(strings.Join(spellings, ""), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return true
	}
	for _, r := range word {
		if !unicode.Is(unicode.Han, r) {
			continue
		}
		found := false
		for _, s := range spellings {
			if strings.ContainsRune(s, r) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
