package editor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVocabCatalogLookup(t *testing.T) {
	if m := (*VocabCatalog)(nil).Lookup("駅", "えき"); m.Matched {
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

	if m := cat.Lookup("逢う", "あう"); !m.Matched || m.Kanji != "会う" || !m.HasAudio || m.Level != "N5" {
		t.Errorf("alt match = %+v", m)
	}
	if m := cat.Lookup("私", "わたくし"); !m.Matched || m.Level != "N3" {
		t.Errorf("homograph disambiguation = %+v", m)
	}
	if m := cat.Lookup("私", ""); m.Matched {
		t.Errorf("ambiguous homograph without reading should not match: %+v", m)
	}
	if m := cat.Lookup("子ども", "こども"); !m.Matched || m.Kanji != "子供" {
		t.Errorf("kana fallback matching shared kanji failed: %+v", m)
	}
	if m := cat.Lookup("山", "やま"); m.Matched {
		t.Errorf("unknown word matched: %+v", m)
	}
}
