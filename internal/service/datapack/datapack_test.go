package datapack_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestLoadEmptyDirReturnsDefaults(t *testing.T) {
	loaded, err := datapack.Load("")
	if err != nil {
		t.Fatalf("Load(\"\"): %v", err)
	}
	if len(loaded.Catalog.Words) != len(domain.StarterWords) {
		t.Errorf("len(Words) = %d, want %d", len(loaded.Catalog.Words), len(domain.StarterWords))
	}
	if len(loaded.Catalog.Particles) != 0 || len(loaded.Catalog.Cloze) != 0 || len(loaded.Catalog.KanaAudio) != 0 {
		t.Errorf("unexpected non-default data: particles=%d cloze=%d kanaAudio=%d",
			len(loaded.Catalog.Particles), len(loaded.Catalog.Cloze), len(loaded.Catalog.KanaAudio))
	}
	if got := loaded.Catalog.Grammar.PointsFor("Sample Japanese 1"); len(got) != 0 {
		t.Errorf("unexpected grammar points %d", len(got))
	}
	if len(loaded.ReadingSources) != 0 {
		t.Errorf("ReadingSources = %+v, want empty", loaded.ReadingSources)
	}
}

func TestLoadFullPackMergesStarterWordsAndLoadsAllFiles(t *testing.T) {
	dir := t.TempDir()

	words := append([]domain.Word{
		{Kanji: "食べる", Kana: "たべる", Romaji: "taberu", Simple: "[他動2]吃", Audio: "custom-taberu.mp3", Level: domain.LevelN5},
	}, testutil.Words()...)
	writePackJSON(t, filepath.Join(dir, "words.json"), words)
	writePackJSON(t, filepath.Join(dir, "particles.json"), testutil.Particles())
	writePackJSON(t, filepath.Join(dir, "cloze.json"), testutil.Cloze())
	writePackJSON(t, filepath.Join(dir, "kana-audio.json"), testutil.KanaAudio())
	writePackJSON(t, filepath.Join(dir, "grammar", "sample.json"), testutil.SampleGrammarBook())
	writePackJSON(t, filepath.Join(dir, "reading-sources.json"), []reading.Source{
		{
			ID:      "custom",
			Name:    "Custom RSS",
			URL:     "https://news.example.com/",
			FeedURL: "https://news.example.com/rss.xml",
			License: "CC BY 4.0",
		},
	})

	loaded, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}

	taberu, ok := loaded.Catalog.FindWord("食べる\tたべる")
	if !ok || taberu.Audio != "custom-taberu.mp3" {
		t.Errorf("FindWord(食べる) = (%+v, %v), want primary audio override", taberu, ok)
	}
	if _, ok := loaded.Catalog.FindWord("働く\tはたらく"); !ok {
		t.Error("expected StarterWords fallback entry 働く to remain present")
	}
	if len(loaded.Catalog.Particles) != len(testutil.Particles()) {
		t.Errorf("len(Particles) = %d, want %d", len(loaded.Catalog.Particles), len(testutil.Particles()))
	}
	if len(loaded.Catalog.Cloze) != len(testutil.Cloze()) {
		t.Errorf("len(Cloze) = %d, want %d", len(loaded.Catalog.Cloze), len(testutil.Cloze()))
	}
	if got := loaded.Catalog.KanaAudioFile("あ"); got != "kana/00000000000000000000000000000001.mp3" {
		t.Errorf("KanaAudioFile(あ) = %q, want kana/00000000000000000000000000000001.mp3", got)
	}
	if _, ok := loaded.Catalog.Grammar.PointByKey("sample-01-wa"); !ok {
		t.Error("expected sample-01-wa grammar point to be loaded")
	}
	wantExtra := []reading.Source{{
		ID:      "custom",
		Name:    "Custom RSS",
		URL:     "https://news.example.com/",
		FeedURL: "https://news.example.com/rss.xml",
		License: "CC BY 4.0",
	}}
	if !slices.Equal(loaded.ReadingSources, wantExtra) {
		t.Errorf("ReadingSources = %+v, want %+v", loaded.ReadingSources, wantExtra)
	}
	allSources := reading.New(loaded.ReadingSources...).Sources()
	wantAll := append(reading.DefaultSources(), wantExtra...)
	if !slices.Equal(allSources, wantAll) {
		t.Errorf("reading.New(extra).Sources() = %+v, want %+v", allSources, wantAll)
	}
	wantFiles := []string{"cloze.json", "grammar/sample.json", "kana-audio.json", "particles.json", "reading-sources.json", "words.json"}
	if !slices.Equal(loaded.Files, wantFiles) {
		t.Errorf("Files = %v, want %v", loaded.Files, wantFiles)
	}
	if loaded.Attribution != "" {
		t.Errorf("Attribution = %q, want empty without ATTRIBUTION.md", loaded.Attribution)
	}
}

func TestLoadReadsAttribution(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"trimmed", "\n# Credits\n\n- Sample source\n\n", "# Credits\n\n- Sample source"},
		{"blank file counts as none", "  \n", ""},
		{"capped", strings.Repeat("a", 70<<10), strings.Repeat("a", 64<<10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "ATTRIBUTION.md"), []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			loaded, err := datapack.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Attribution != tt.want {
				t.Errorf("Attribution = %d bytes, want %d", len(loaded.Attribution), len(tt.want))
			}
			wantFiles := []string{"ATTRIBUTION.md"}
			if tt.want == "" {
				wantFiles = nil
			}
			if !slices.Equal(loaded.Files, wantFiles) {
				t.Errorf("Files = %v, want %v", loaded.Files, wantFiles)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	t.Run("missing dir", func(t *testing.T) {
		if _, err := datapack.Load(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
			t.Fatal("expected error for missing directory")
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "words.json"), []byte("{bad json"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := datapack.Load(dir); err == nil {
			t.Fatal("expected error for malformed words.json")
		}
	})

	t.Run("invalid grammar regex", func(t *testing.T) {
		dir := t.TempDir()
		book := domain.GrammarBookFile{
			Book: "Bad Regex Book",
			Points: []domain.GrammarPointDef{
				{Key: "bad-01", Lesson: 1, Blanks: []string{"([unclosed"}},
			},
		}
		writePackJSON(t, filepath.Join(dir, "grammar", "bad.json"), book)
		if _, err := datapack.Load(dir); err == nil {
			t.Fatal("expected error for invalid grammar regex")
		}
	})

	for _, id := range []string{"n5", "globalvoices"} {
		t.Run("reserved source "+id, func(t *testing.T) {
			dir := t.TempDir()
			writePackJSON(t, filepath.Join(dir, "reading-sources.json"), []reading.Source{
				{ID: id, Name: "Dup", URL: "https://example.com/", FeedURL: "https://example.com/rss.xml"},
			})
			if _, err := datapack.Load(dir); err == nil {
				t.Fatalf("expected error for reserved source ID %q", id)
			}
		})
	}

	t.Run("duplicate custom reading source", func(t *testing.T) {
		dir := t.TempDir()
		writePackJSON(t, filepath.Join(dir, "reading-sources.json"), []reading.Source{
			{ID: "dup", Name: "One", URL: "https://one.example.com/", FeedURL: "https://one.example.com/rss.xml"},
			{ID: "dup", Name: "Two", URL: "https://two.example.com/", FeedURL: "https://two.example.com/rss.xml"},
		})
		if _, err := datapack.Load(dir); err == nil {
			t.Fatal("expected error for duplicate reading source ID")
		}
	})

	for _, tc := range []struct {
		name string
		src  reading.Source
	}{
		{
			name: "non-https url",
			src:  reading.Source{ID: "bad", Name: "Bad", URL: "http://news.example.com/", FeedURL: "https://news.example.com/rss.xml"},
		},
		{
			name: "invalid feed url",
			src:  reading.Source{ID: "bad", Name: "Bad", URL: "https://news.example.com/", FeedURL: "not-a-url"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writePackJSON(t, filepath.Join(dir, "reading-sources.json"), []reading.Source{tc.src})
			if _, err := datapack.Load(dir); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func writePackJSON(t *testing.T, path string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadKanjiPackKeepsStarterGlosses(t *testing.T) {
	dir := t.TempDir()
	writePackJSON(t, filepath.Join(dir, "kanji.json"), []domain.Kanji{
		{Char: "日", On: []string{"ニチ", "ジツ"}, Kun: []string{"ひ"}, MeaningEN: "day; sun", Strokes: 4, Level: domain.LevelN5},
		{Char: "鬱", On: []string{"ウツ"}, MeaningEN: "gloom", Strokes: 29, Level: domain.LevelN1},
	})
	loaded, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	kanji := loaded.Catalog.Kanji
	if len(kanji) != len(domain.StarterKanji)+1 || kanji[0].Char != "日" || kanji[1].Char != "鬱" {
		t.Fatalf("kanji pool starts %v (len %d), want the pack first with the starter set appended", kanji[:2], len(kanji))
	}
	if kanji[0].Meaning == "" || kanji[0].MeaningEN != "day; sun" {
		t.Errorf("日 = %+v, want the pack's English with the starter's Chinese gloss", kanji[0])
	}

	empty, err := datapack.Load("")
	if err != nil || len(empty.Catalog.Kanji) != len(domain.StarterKanji) {
		t.Errorf("no pack: %d kanji, want the starter set", len(empty.Catalog.Kanji))
	}
}

func TestLoadGrammarExamplesEnablesOpenGrammar(t *testing.T) {
	if got := defaultOpenGrammarCount(t); got != 0 {
		t.Fatalf("built-in catalog has %d open grammar points with sentences, want 0", got)
	}
	dir := t.TempDir()
	writePackJSON(t, filepath.Join(dir, "grammar-examples.json"), []domain.GrammarExampleSet{
		{Key: "open-n5-desu", Examples: []domain.GrammarExample{
			{JA: "これは本です。", EN: "This is a book.", Source: "Tatoeba", License: "CC BY 2.0 FR", ID: 1, Author: "a"},
		}},
	})
	loaded, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	drill := loaded.Catalog.OpenGrammarDrill("en")
	if len(drill) != 1 || drill[0].ItemKey() != "open-n5-desu" || len(drill[0].Examples) != 1 {
		t.Fatalf("OpenGrammarDrill = %+v, want open-n5-desu with one sentence", drill)
	}
	if !slices.Contains(loaded.Files, "grammar-examples.json") {
		t.Errorf("Files = %v, want grammar-examples.json", loaded.Files)
	}

	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "grammar-examples.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := datapack.Load(bad); err == nil {
		t.Error("malformed grammar-examples.json: want an error")
	}
}

func defaultOpenGrammarCount(t *testing.T) int {
	t.Helper()
	loaded, err := datapack.Load("")
	if err != nil {
		t.Fatal(err)
	}
	return len(loaded.Catalog.OpenGrammarDrill("en"))
}
