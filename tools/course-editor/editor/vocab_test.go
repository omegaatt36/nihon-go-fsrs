package editor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestVocabCatalogLookup(t *testing.T) {
	if m := (*VocabCatalog)(nil).Lookup(course.FileWord{Target: "駅", Reading: "えき"}); m.Matched {
		t.Fatal("nil catalog should not match")
	}
	if got, err := LoadVocabDir(""); err != nil || got != nil {
		t.Fatalf("empty dataDir = (%v, %v), want (nil, nil)", got, err)
	}

	dir := t.TempDir()
	data := `[
  {"Kanji":"会う","Kana":"あう","Simple":"[自動1]見面","Level":"N5","Alts":["逢う"],"Audio":"au.mp3"},
  {"Kanji":"私","Kana":"わたし","Simple":"[代]我","Level":"N5"},
  {"Kanji":"私","Kana":"わたくし","Simple":"[代]本人","Level":"N3"},
  {"Kanji":"子供","Kana":"こども","Simple":"[名]小孩","Level":"N5"}
]`
	if err := os.WriteFile(filepath.Join(dir, "words.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := LoadVocabDir(dir)
	if err != nil {
		t.Fatalf("LoadVocabDir: %v", err)
	}
	if cat.Count() != 4 {
		t.Fatalf("Count = %d, want 4", cat.Count())
	}

	if m := cat.Lookup(course.FileWord{Target: "逢う", Reading: "あう"}); !m.Matched || m.Kanji != "会う" || !m.HasAudio || m.Level != "N5" {
		t.Errorf("alt match = %+v", m)
	}
	if m := cat.Lookup(course.FileWord{Target: "私", Reading: "わたくし"}); !m.Matched || m.Level != "N3" {
		t.Errorf("homograph disambiguation = %+v", m)
	}
	if m := cat.Lookup(course.FileWord{Target: "私", Reading: ""}); m.Matched {
		t.Errorf("ambiguous homograph without reading should not match: %+v", m)
	}
	if m := cat.Lookup(course.FileWord{Target: "子ども", Reading: "こども"}); !m.Matched || m.Kanji != "子供" {
		t.Errorf("kana fallback matching shared kanji failed: %+v", m)
	}
	if m := cat.Lookup(course.FileWord{Target: "山", Reading: "やま"}); m.Matched {
		t.Errorf("unknown word matched: %+v", m)
	}
	if m := cat.Lookup(course.FileWord{Target: "会います", Reading: "あいます", POS: "動詞I"}); !m.Matched || m.Kanji != "会う" {
		t.Errorf("masu match = %+v", m)
	}
}

func TestOrderPreviewKnowsTheWordsOfTheApp(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "words.json"), []byte(`[{"Kanji":"おみやげ","Kana":"おみやげ","Level":"N5"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	pack, err := LoadVocabDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	book := course.File{Book: "Demo", Lessons: []course.FileLesson{{
		Lesson:   1,
		Words:    []course.FileWord{{Target: "駅", Reading: "えき"}},
		Examples: []course.FileExample{{Target: "私はこちらこそと言いました。", Meaning: "我說彼此彼此。"}},
	}}}
	preview := Validate(book, course.GrammarBookFile{}, nil).Lessons[0].OrderPreviews[0]
	if !slices.Contains(preview.Chunks, "こちらこそと") {
		t.Errorf("chunks = %q, want こちらこそ in one piece", preview.Chunks)
	}
	if words := OrderWords(book, pack); !words["おみやげ"] {
		t.Errorf("order words of the pack missing: %v", words)
	}
	if OrderWords(book, nil)["おみやげ"] {
		t.Error("a pack word leaked into the built-in words")
	}
}
