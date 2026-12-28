package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type VocabMatch struct {
	Matched  bool
	Kanji    string
	Kana     string
	Level    string
	Simple   string
	HasAudio bool
}

type vocabEntry struct {
	jpcourse.VocabEntry
	Audio string `json:"Audio"`
}

type VocabCatalog struct {
	entries []vocabEntry
	matcher *jpcourse.VocabIndex
	order   map[string]bool
}

var builtinOrderVocabulary = jpcourse.OrderVocabulary(nil)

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
	words := make([]jpcourse.VocabEntry, len(entries))
	for i, e := range entries {
		words[i] = e.VocabEntry
	}
	return &VocabCatalog{entries: entries, matcher: jpcourse.NewVocabIndex(words), order: jpcourse.OrderVocabulary(words)}, nil
}

func (v *VocabCatalog) orderVocabulary() map[string]bool {
	if v == nil {
		return builtinOrderVocabulary
	}
	return v.order
}

func (v *VocabCatalog) Count() int {
	if v == nil {
		return 0
	}
	return len(v.entries)
}

func (v *VocabCatalog) Lookup(w course.FileWord) VocabMatch {
	if v == nil {
		return VocabMatch{}
	}
	i, ok := v.matcher.MatchCourseWord(w.Target, w.Reading, w.POS, w.Meaning)
	if !ok {
		return VocabMatch{}
	}
	return toVocabMatch(v.entries[i])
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
