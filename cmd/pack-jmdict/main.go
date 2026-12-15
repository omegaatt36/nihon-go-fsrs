// Command pack-jmdict builds an openly licensed external data pack (words.json,
// kanji.json, grammar-examples.json and ATTRIBUTION.md) from EDRDG JMdict and
// KANJIDIC2, open-anki-jlpt-decks JLPT N5-N1 CSVs, and Tatoeba example sentence
// archives.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	jmdictDefaultURL    = "http://ftp.edrdg.org/pub/Nihongo/JMdict_e.gz"
	jlptCSVBaseURL      = "https://raw.githubusercontent.com/jamsinclair/open-anki-jlpt-decks/main/src/"
	tatoebaExportsBase  = "https://downloads.tatoeba.org/exports/"
	tatoebaPerLangBase  = tatoebaExportsBase + "per_language/"
	downloadHTTPTimeout = 10 * time.Minute
)

type config struct {
	dataDir    string
	cacheDir   string
	download   bool
	jmdictPath string
	jlptDir    string
	tatoebaDir string
	noExamples bool
	kanjidic   string
	noKanji    bool
	noGrammar  bool
	lang       string
	maxWords   int
	logW       io.Writer
}

type packSummary struct {
	GeneratedAt string
	Lang        string
	Stats       buildStats
	UsedJLPTCSV bool
	TotalWords  int
	ByLevel     map[domain.JLPTLevel]int
	Verbs       int
	Adjectives  int
	WithExample int
	Kanji       int
	KanjiLevels map[domain.JLPTLevel]int
	Grammar     []domain.GrammarExampleSet
}

func main() {
	var cfg config
	flag.StringVar(&cfg.dataDir, "data-dir", filepath.Join("tmp", "open-pack"), "output directory receiving words.json, kanji.json and ATTRIBUTION.md")
	flag.StringVar(&cfg.cacheDir, "cache-dir", filepath.Join("tmp", "jmdict-cache"), "directory storing downloaded or cached upstream archives")
	flag.BoolVar(&cfg.download, "download", false, "download missing JMdict, KANJIDIC2, JLPT CSV, and Tatoeba files into --cache-dir")
	flag.StringVar(&cfg.jmdictPath, "jmdict", "", "path to JMdict_e.gz or JMdict_e.xml (default <cache-dir>/JMdict_e.gz)")
	flag.StringVar(&cfg.jlptDir, "jlpt-dir", "", "directory containing n5.csv..n1.csv (default <cache-dir>/jlpt)")
	flag.StringVar(&cfg.tatoebaDir, "tatoeba-dir", "", "directory containing Tatoeba archives (default <cache-dir>/tatoeba)")
	flag.BoolVar(&cfg.noExamples, "no-examples", false, "skip Tatoeba example sentence matching")
	flag.StringVar(&cfg.kanjidic, "kanjidic", "", "path to kanjidic2.xml.gz or kanjidic2.xml (default <cache-dir>/kanjidic2.xml.gz)")
	flag.BoolVar(&cfg.noKanji, "no-kanji", false, "skip KANJIDIC2 and emit no kanji.json")
	flag.BoolVar(&cfg.noGrammar, "no-grammar", false, "skip Tatoeba example sentences for the built-in N5 grammar points and emit no grammar-examples.json")
	flag.StringVar(&cfg.lang, "lang", "en", "gloss and example preference: en or zh-TW")
	flag.IntVar(&cfg.maxWords, "max-words", 0, "optional cap on emitted words (0 = unlimited)")
	flag.Parse()
	cfg.logW = os.Stderr

	if err := run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "pack-jmdict: %v\n", err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	if cfg.lang == "" {
		cfg.lang = "en"
	}
	if cfg.lang != "en" && cfg.lang != "zh-TW" {
		return fmt.Errorf("unsupported --lang %q (want en or zh-TW)", cfg.lang)
	}
	if cfg.logW == nil {
		cfg.logW = io.Discard
	}
	if cfg.jmdictPath == "" {
		cfg.jmdictPath = filepath.Join(cfg.cacheDir, "JMdict_e.gz")
	}
	if cfg.jlptDir == "" {
		cfg.jlptDir = filepath.Join(cfg.cacheDir, "jlpt")
	}
	if cfg.tatoebaDir == "" {
		cfg.tatoebaDir = filepath.Join(cfg.cacheDir, "tatoeba")
	}
	if cfg.kanjidic == "" {
		cfg.kanjidic = filepath.Join(cfg.cacheDir, "kanjidic2.xml.gz")
	}

	if cfg.download {
		if err := ensureDownloads(cfg); err != nil {
			return err
		}
	}

	idx, err := loadJMdict(cfg.jmdictPath)
	if err != nil {
		return err
	}
	fmt.Fprintf(cfg.logW, "loaded %d JMdict entries\n", len(idx.entries))

	var words []domain.Word
	var stats buildStats
	usedJLPT := hasJLPTFiles(cfg.jlptDir)
	if usedJLPT {
		rows, err := loadJLPTDir(cfg.jlptDir)
		if err != nil {
			return err
		}
		words, stats = buildWordsFromJLPT(idx, rows, cfg.lang)
	} else {
		words = idx.fallbackWords(cfg.lang)
		stats.JMdictMatched = len(words)
	}

	if cfg.maxWords > 0 && len(words) > cfg.maxWords {
		words = words[:cfg.maxWords]
	}

	exampleMatches := 0
	if !cfg.noExamples && hasTatoebaFiles(cfg.tatoebaDir) {
		matcher, err := loadTatoebaMatcher(cfg.tatoebaDir, cfg.lang)
		if err != nil {
			return err
		}
		exampleMatches = matcher.assignExamples(words)
		fmt.Fprintf(cfg.logW, "loaded %d translated Tatoeba sentences; matched %d words\n", len(matcher.sentences), exampleMatches)
	} else if !cfg.noExamples {
		fmt.Fprintf(cfg.logW, "tatoeba files not found in %s; emitting words without examples (pass --download to fetch)\n", cfg.tatoebaDir)
	}

	var kanji []domain.Kanji
	if !cfg.noKanji && fileExists(cfg.kanjidic) {
		kanji, err = loadKanjidic(cfg.kanjidic)
		if err != nil {
			return err
		}
	} else if !cfg.noKanji {
		fmt.Fprintf(cfg.logW, "kanjidic not found at %s; emitting no kanji.json (pass --download to fetch)\n", cfg.kanjidic)
	}

	var grammar []domain.GrammarExampleSet
	if !cfg.noGrammar && hasGrammarTatoebaFiles(cfg.tatoebaDir) {
		grammar, err = buildGrammarExamples(cfg.tatoebaDir)
		if err != nil {
			return err
		}
	} else if !cfg.noGrammar {
		fmt.Fprintf(cfg.logW, "tatoeba files not found in %s; emitting no grammar-examples.json (pass --download to fetch)\n", cfg.tatoebaDir)
	}

	summary := summarizePack(words, stats, usedJLPT, cfg.lang)
	summary.Grammar = grammar
	summary.Kanji = len(kanji)
	summary.KanjiLevels = kanjiLevelCounts(kanji)
	if err := writeWordsJSON(filepath.Join(cfg.dataDir, "words.json"), words); err != nil {
		return err
	}
	if len(kanji) > 0 {
		if err := writeKanjiJSON(filepath.Join(cfg.dataDir, "kanji.json"), kanji); err != nil {
			return err
		}
		fmt.Fprintf(cfg.logW, "wrote %s: %d kanji (N5:%d N4:%d N2:%d N1:%d)\n",
			filepath.Join(cfg.dataDir, "kanji.json"), len(kanji),
			summary.KanjiLevels[domain.LevelN5], summary.KanjiLevels[domain.LevelN4],
			summary.KanjiLevels[domain.LevelN2], summary.KanjiLevels[domain.LevelN1])
	}
	if len(grammar) > 0 {
		path := filepath.Join(cfg.dataDir, grammarExamplesName)
		if err := writeGrammarExamplesJSON(path, grammar); err != nil {
			return err
		}
		sentences := 0
		for _, s := range grammar {
			sentences += len(s.Examples)
		}
		fmt.Fprintf(cfg.logW, "wrote %s: %d sentences for %d of %d grammar points\n", path, sentences, len(grammar), len(domain.StarterGrammar))
	}
	if err := writeAttribution(filepath.Join(cfg.dataDir, "ATTRIBUTION.md"), summary); err != nil {
		return err
	}

	fmt.Fprintf(cfg.logW,
		"wrote %s: %d words (N5:%d N4:%d N3:%d N2:%d N1:%d), %d verbs, %d adjectives, %d with examples (matched=%d fallback=%d skipped=%d)\n",
		filepath.Join(cfg.dataDir, "words.json"),
		summary.TotalWords,
		summary.ByLevel[domain.LevelN5],
		summary.ByLevel[domain.LevelN4],
		summary.ByLevel[domain.LevelN3],
		summary.ByLevel[domain.LevelN2],
		summary.ByLevel[domain.LevelN1],
		summary.Verbs,
		summary.Adjectives,
		summary.WithExample,
		stats.JMdictMatched,
		stats.CSVFallback,
		stats.Skipped,
	)
	return nil
}

func summarizePack(words []domain.Word, stats buildStats, usedJLPT bool, lang string) packSummary {
	s := packSummary{
		GeneratedAt: time.Now().UTC().Format("2006-01-02"),
		Lang:        lang,
		Stats:       stats,
		UsedJLPTCSV: usedJLPT,
		TotalWords:  len(words),
		ByLevel:     make(map[domain.JLPTLevel]int, 5),
	}
	for _, w := range words {
		s.ByLevel[w.Level]++
		if domain.IsVerb(w) {
			s.Verbs++
		}
		if domain.IsAdjective(w) {
			s.Adjectives++
		}
		if w.ExampleJP != "" {
			s.WithExample++
		}
	}
	return s
}

func writeWordsJSON(path string, words []domain.Word) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(words, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal words: %w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Rename(tmp, path)
}

func writeAttribution(path string, s packSummary) error {
	var b strings.Builder
	b.WriteString("# Open Data Pack Attribution\n\n")
	fmt.Fprintf(&b, "- Generated on: `%s`\n", s.GeneratedAt)
	fmt.Fprintf(&b, "- Gloss mode: `%s`\n", s.Lang)
	fmt.Fprintf(&b, "- Vocabulary entries: **%d** (`N5: %d`, `N4: %d`, `N3: %d`, `N2: %d`, `N1: %d`)\n",
		s.TotalWords,
		s.ByLevel[domain.LevelN5],
		s.ByLevel[domain.LevelN4],
		s.ByLevel[domain.LevelN3],
		s.ByLevel[domain.LevelN2],
		s.ByLevel[domain.LevelN1],
	)
	fmt.Fprintf(&b, "- Conjugatable entries: **%d verbs**, **%d adjectives**\n", s.Verbs, s.Adjectives)
	fmt.Fprintf(&b, "- Entries with example sentences: **%d**\n", s.WithExample)
	if s.Kanji > 0 {
		fmt.Fprintf(&b, "- Kanji entries: **%d** (`N5: %d`, `N4: %d`, `N2: %d`, `N1: %d`; KANJIDIC2 keeps the pre-2010 four-level JLPT lists, so no kanji is tagged N3)\n",
			s.Kanji, s.KanjiLevels[domain.LevelN5], s.KanjiLevels[domain.LevelN4], s.KanjiLevels[domain.LevelN2], s.KanjiLevels[domain.LevelN1])
	}
	b.WriteString("\n## Data Sources & Licenses\n\n")
	b.WriteString("This generated data pack (`words.json`, `kanji.json`, `grammar-examples.json` and any `particles.json` / `cloze.json` derived from it) is separate from the MIT-licensed source code of `nihon-go-fsrs` and incorporates third-party open-licensed datasets:\n\n")
	n := 1
	b.WriteString("1. **JMdict / EDRDG** (`JMdict_e.gz`)\n")
	b.WriteString("   - Source: Electronic Dictionary Research and Development Group (https://www.edrdg.org/jmdict/j_jmdict.html)\n")
	b.WriteString("   - License: **CC BY-SA 4.0** (https://creativecommons.org/licenses/by-sa/4.0/, EDRDG Licence: https://www.edrdg.org/edrdg/licence.html)\n")
	if s.Kanji > 0 {
		n++
		fmt.Fprintf(&b, "\n%d. **KANJIDIC2 / EDRDG** (`kanjidic2.xml.gz`, used for `kanji.json`)\n", n)
		b.WriteString("   - Source: Electronic Dictionary Research and Development Group, KANJIDIC Project (https://www.edrdg.org/wiki/index.php/KANJIDIC_Project)\n")
		b.WriteString("   - License: **CC BY-SA 4.0** (https://creativecommons.org/licenses/by-sa/4.0/, EDRDG Licence: https://www.edrdg.org/edrdg/licence.html)\n")
		b.WriteString("   - Fields used: character, Japanese on/kun readings, English meanings, stroke count and JLPT level. Fields from other contributors (such as SKIP codes) are not used.\n")
	}
	if s.WithExample > 0 || len(s.Grammar) > 0 {
		n++
		fmt.Fprintf(&b, "\n%d. **Tatoeba Sentence Corpus & Translation Links** (`jpn_sentences.tsv.bz2`, `eng_sentences.tsv.bz2`, `links.tar.bz2`)\n", n)
		b.WriteString("   - Source: Tatoeba contributors (https://tatoeba.org/en/downloads)\n")
		b.WriteString("   - License: **CC BY 2.0 FR** (https://creativecommons.org/licenses/by/2.0/fr/)\n")
	}
	if s.UsedJLPTCSV {
		n++
		fmt.Fprintf(&b, "\n%d. **JLPT N5–N1 Level Mappings** (`n5.csv`..`n1.csv`)\n", n)
		b.WriteString("   - Source: `jamsinclair/open-anki-jlpt-decks` (https://github.com/jamsinclair/open-anki-jlpt-decks, MIT License) compiled from Jonathan Waller's JLPT lists (https://www.tanos.co.uk/jlpt/, CC-BY)\n")
	}
	if len(s.Grammar) > 0 {
		writeGrammarCredits(&b, s.Grammar)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func ensureDownloads(cfg config) error {
	client := &http.Client{Timeout: downloadHTTPTimeout}
	type item struct {
		url, dst string
	}
	downloads := []item{
		{url: jmdictDefaultURL, dst: cfg.jmdictPath},
	}
	if !cfg.noKanji {
		downloads = append(downloads, item{url: kanjidicDefaultURL, dst: cfg.kanjidic})
	}
	for _, spec := range jlptFiles {
		downloads = append(downloads, item{
			url: jlptCSVBaseURL + spec.filename,
			dst: filepath.Join(cfg.jlptDir, spec.filename),
		})
	}
	if !cfg.noExamples {
		downloads = append(downloads,
			item{url: tatoebaPerLangBase + "jpn/jpn_sentences.tsv.bz2", dst: filepath.Join(cfg.tatoebaDir, "jpn_sentences.tsv.bz2")},
			item{url: tatoebaPerLangBase + "eng/eng_sentences.tsv.bz2", dst: filepath.Join(cfg.tatoebaDir, "eng_sentences.tsv.bz2")},
			item{url: tatoebaExportsBase + "links.tar.bz2", dst: filepath.Join(cfg.tatoebaDir, "links.tar.bz2")},
		)
		if cfg.lang == "zh-TW" {
			downloads = append(downloads, item{
				url: tatoebaPerLangBase + "cmn/cmn_sentences.tsv.bz2",
				dst: filepath.Join(cfg.tatoebaDir, "cmn_sentences.tsv.bz2"),
			})
		}
	}
	if !cfg.noGrammar {
		// The detailed exports name each sentence's contributor, which the
		// grammar examples credit one by one.
		for _, lang := range []string{"jpn", "eng", "cmn"} {
			name := lang + "_sentences_detailed.tsv.bz2"
			downloads = append(downloads, item{url: tatoebaPerLangBase + lang + "/" + name, dst: filepath.Join(cfg.tatoebaDir, name)})
		}
		if cfg.noExamples {
			downloads = append(downloads, item{url: tatoebaExportsBase + "links.tar.bz2", dst: filepath.Join(cfg.tatoebaDir, "links.tar.bz2")})
		}
	}

	for _, d := range downloads {
		if fileExists(d.dst) {
			continue
		}
		fmt.Fprintf(cfg.logW, "downloading %s -> %s\n", d.url, d.dst)
		if err := downloadAtomic(client, d.url, d.dst); err != nil {
			return err
		}
	}
	return nil
}

func downloadAtomic(client *http.Client, rawURL, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	resp, err := client.Get(rawURL)
	if err != nil {
		return fmt.Errorf("download %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %s", rawURL, resp.Status)
	}

	tmp := dst + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write %s: %w", dst, err)
	}
	if n == 0 {
		_ = os.Remove(tmp)
		return fmt.Errorf("downloaded empty file from %s", rawURL)
	}
	return os.Rename(tmp, dst)
}
