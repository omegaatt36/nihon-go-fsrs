package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
)

// sampleKanjidicXML is a hand-written fixture in KANJIDIC2's shape, not real
// dictionary data.
const sampleKanjidicXML = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE kanjidic2 [
<!ELEMENT kanjidic2 (header,character*)>
]>
<kanjidic2>
<header><file_version>4</file_version></header>
<character>
<literal>甲</literal>
<misc><grade>1</grade><stroke_count>5</stroke_count><freq>40</freq><jlpt>4</jlpt></misc>
<reading_meaning><rmgroup>
<reading r_type="pinyin">jia3</reading>
<reading r_type="ja_on">コウ</reading>
<reading r_type="ja_kun">きのえ</reading>
<reading r_type="ja_kun">-こう.ら</reading>
<meaning>first</meaning>
<meaning m_lang="fr">premier</meaning>
<meaning>armor</meaning>
<meaning>shell</meaning>
<meaning>grade A</meaning>
</rmgroup><nanori>かつ</nanori></reading_meaning>
</character>
<character>
<literal>乙</literal>
<misc><stroke_count>1</stroke_count><stroke_count>2</stroke_count><freq>10</freq><jlpt>4</jlpt></misc>
<reading_meaning><rmgroup>
<reading r_type="ja_on">オツ</reading>
<meaning>second</meaning>
</rmgroup></reading_meaning>
</character>
<character>
<literal>丙</literal>
<misc><stroke_count>5</stroke_count><jlpt>2</jlpt></misc>
<reading_meaning><rmgroup><reading r_type="ja_on">ヘイ</reading><meaning>third</meaning></rmgroup></reading_meaning>
</character>
<character>
<literal>丁</literal>
<misc><stroke_count>2</stroke_count><freq>5</freq></misc>
<reading_meaning><rmgroup><reading r_type="ja_on">テイ</reading><meaning>fourth</meaning></rmgroup></reading_meaning>
</character>
<character>
<literal>戊</literal>
<misc><stroke_count>5</stroke_count><jlpt>1</jlpt></misc>
<reading_meaning><rmgroup><reading r_type="pinyin">wu4</reading><meaning>fifth</meaning></rmgroup></reading_meaning>
</character>
</kanjidic2>
`

func TestParseKanjidic(t *testing.T) {
	kanji, err := parseKanjidic(strings.NewReader(sampleKanjidicXML))
	if err != nil {
		t.Fatalf("parseKanjidic: %v", err)
	}
	chars := make([]string, len(kanji))
	for i, k := range kanji {
		chars[i] = k.Char
	}
	// 丁 has no JLPT level and 戊 no Japanese reading, so both are dropped;
	// N5 comes first, ordered by frequency rank.
	if want := []string{"乙", "甲", "丙"}; !slices.Equal(chars, want) {
		t.Fatalf("chars = %v, want %v", chars, want)
	}
	got := kanji[1]
	want := domain.Kanji{
		Char:      "甲",
		On:        []string{"コウ"},
		Kun:       []string{"きのえ", "-こう.ら"},
		MeaningEN: "first; armor; shell",
		Strokes:   5,
		Level:     domain.LevelN5,
	}
	if got.Char != want.Char || !slices.Equal(got.On, want.On) || !slices.Equal(got.Kun, want.Kun) ||
		got.MeaningEN != want.MeaningEN || got.Meaning != "" || got.Strokes != want.Strokes || got.Level != want.Level {
		t.Errorf("甲 = %+v, want %+v", got, want)
	}
	if kanji[0].Strokes != 1 {
		t.Errorf("乙 strokes = %d, want the first stroke count", kanji[0].Strokes)
	}
	if kanji[2].Level != domain.LevelN2 {
		t.Errorf("丙 level = %q, want old level 2 mapped to N2", kanji[2].Level)
	}
}

func TestRunWritesKanjiPack(t *testing.T) {
	tmp := t.TempDir()
	jmdictPath := filepath.Join(tmp, "JMdict_e.xml")
	if err := os.WriteFile(jmdictPath, []byte(sampleJMdictXML), 0o600); err != nil {
		t.Fatal(err)
	}
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	if _, err := gz.Write([]byte(sampleKanjidicXML)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	kanjidicPath := filepath.Join(tmp, "kanjidic2.xml.gz")
	if err := os.WriteFile(kanjidicPath, gzBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	if err := run(config{dataDir: outDir, cacheDir: tmp, jmdictPath: jmdictPath, kanjidic: kanjidicPath, noExamples: true, lang: "en"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	loaded, err := datapack.Load(outDir)
	if err != nil {
		t.Fatalf("datapack.Load: %v", err)
	}
	if loaded.Catalog.Kanji[0].Char != "乙" || len(loaded.Catalog.Kanji) != 3+len(domain.StarterKanji) {
		t.Errorf("kanji pool starts %q with %d entries, want the pack before the starter set", loaded.Catalog.Kanji[0].Char, len(loaded.Catalog.Kanji))
	}
	attr, err := os.ReadFile(filepath.Join(outDir, "ATTRIBUTION.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"KANJIDIC2", "KANJIDIC_Project", "SKIP codes) are not used", "no kanji is tagged N3"} {
		if !strings.Contains(string(attr), want) {
			t.Errorf("ATTRIBUTION.md missing %q", want)
		}
	}

	noKanjiDir := filepath.Join(tmp, "no-kanji")
	if err := run(config{dataDir: noKanjiDir, cacheDir: tmp, jmdictPath: jmdictPath, kanjidic: kanjidicPath, noExamples: true, noKanji: true, lang: "en"}); err != nil {
		t.Fatalf("run --no-kanji: %v", err)
	}
	if _, err := os.Stat(filepath.Join(noKanjiDir, "kanji.json")); !os.IsNotExist(err) {
		t.Errorf("--no-kanji wrote kanji.json (stat err %v)", err)
	}
}
