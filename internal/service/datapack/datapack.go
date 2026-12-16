// Package datapack loads optional external Japanese vocabulary, kanji, cloze,
// audio, grammar, grammar example and reading-source files from a directory at startup.
package datapack

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

// Loaded holds the runtime catalog and reading sources resolved from a data
// pack directory (or the built-in defaults when dir is empty).
type Loaded struct {
	Catalog        *domain.Catalog
	ReadingSources []reading.Source
	// Files names the data pack files that were found, relative to the pack
	// directory, so the app can show what it is running on.
	Files []string
	// Attribution is the pack's ATTRIBUTION.md, if it has one.
	Attribution string
	// AudioFiles names the manifest and attribution files found in audioDir.
	AudioFiles []string
	// AudioAttribution is the audio pack's ATTRIBUTION.audio.md, if present.
	AudioAttribution string
	// AudioPackClips counts clips indexed by audio-manifest.json.
	AudioPackClips int
}

// attributionFile is the credits file cmd/pack-jmdict writes next to the data.
const attributionFile = "ATTRIBUTION.md"

// grammarExamplesFile holds the example sentences of the built-in open grammar
// points (domain.StarterGrammar), written by cmd/pack-jmdict.
const grammarExamplesFile = "grammar-examples.json"

// maxAttributionBytes bounds the credits text kept in memory and served.
const maxAttributionBytes = 64 << 10

// Load reads optional data pack JSON files from dir. When dir is empty or
// whitespace, it returns the built-in starter catalog with no extra reading
// sources. Missing individual files inside an existing dir are ignored;
// malformed files or an invalid dir path return an error.
func Load(dir string) (*Loaded, error) {
	return LoadWithAudio(dir, "")
}

// LoadWithAudio loads optional data pack JSON files from dataDir and overlays
// optional audio-manifest.json and ATTRIBUTION.audio.md from audioDir before
// building the immutable Catalog indices.
func LoadWithAudio(dataDir, audioDir string) (*Loaded, error) {
	dir := strings.TrimSpace(dataDir)
	audioDir = strings.TrimSpace(audioDir)

	var files []string
	words := domain.StarterWords
	var particles []domain.ParticleSentence
	var cloze []domain.ClozeSentence
	var kanaAudio map[string]string
	var grammar *domain.GrammarCatalog
	var sources []reading.Source
	var extKanji []domain.Kanji
	var hasKanji bool
	var grammarExamples []domain.GrammarExampleSet
	var hasGrammarExamples bool
	var attribution string

	if dir != "" {
		info, err := os.Stat(dir)
		if err != nil {
			return nil, fmt.Errorf("datapack: stat %s: %w", dir, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("datapack: %s is not a directory", dir)
		}

		read := func(name string, target any) (bool, error) {
			ok, err := readOptionalJSON(filepath.Join(dir, name), target)
			if ok {
				files = append(files, name)
			}
			return ok, err
		}

		var extWords []domain.Word
		if ok, err := read("words.json", &extWords); err != nil {
			return nil, err
		} else if ok {
			words = domain.MergeVocabulary(extWords, domain.StarterWords)
		}

		if _, err := read("particles.json", &particles); err != nil {
			return nil, err
		}
		if _, err := read("cloze.json", &cloze); err != nil {
			return nil, err
		}
		if _, err := read("kana-audio.json", &kanaAudio); err != nil {
			return nil, err
		}

		var grammarFiles []string
		grammar, grammarFiles, err = loadGrammarDir(filepath.Join(dir, "grammar"))
		if err != nil {
			return nil, err
		}
		for _, name := range grammarFiles {
			files = append(files, "grammar/"+name)
		}

		var ok bool
		sources, ok, err = loadReadingSources(filepath.Join(dir, "reading-sources.json"))
		if err != nil {
			return nil, err
		}
		if ok {
			files = append(files, "reading-sources.json")
		}

		hasKanji, err = read("kanji.json", &extKanji)
		if err != nil {
			return nil, err
		}
		hasGrammarExamples, err = read(grammarExamplesFile, &grammarExamples)
		if err != nil {
			return nil, err
		}

		attribution, err = readAttribution(filepath.Join(dir, attributionFile))
		if err != nil {
			return nil, err
		}
		if attribution != "" {
			files = append(files, attributionFile)
		}
		sort.Strings(files)
	}

	var manifest *domain.AudioManifest
	var audioFiles []string
	var audioAttribution string
	var audioPackClips int
	if audioDir != "" {
		var err error
		manifest, err = loadAudioManifest(audioDir)
		if err != nil {
			return nil, err
		}
		if manifest != nil {
			audioFiles = append(audioFiles, audioManifestFile)
			audioPackClips = len(manifest.Items)
			words, kanaAudio = applyAudioManifest(words, kanaAudio, manifest, audioDir)
		}
		audioAttribution, err = readAttribution(filepath.Join(audioDir, audioAttributionFile))
		if err != nil {
			return nil, err
		}
		if audioAttribution != "" {
			audioFiles = append(audioFiles, audioAttributionFile)
		}
		sort.Strings(audioFiles)
	}

	catalog := domain.NewCatalog(words, particles, cloze, kanaAudio, grammar).WithAudioManifest(manifest)
	if hasKanji {
		catalog = catalog.WithKanji(domain.MergeKanji(extKanji, domain.StarterKanji))
	}
	if hasGrammarExamples {
		og, err := domain.NewOpenGrammar(domain.StarterGrammar, grammarExamples)
		if err != nil {
			return nil, fmt.Errorf("datapack: %s: %w", grammarExamplesFile, err)
		}
		catalog = catalog.WithOpenGrammar(og)
	}

	return &Loaded{
		Catalog:          catalog,
		ReadingSources:   sources,
		Files:            files,
		Attribution:      attribution,
		AudioFiles:       audioFiles,
		AudioAttribution: audioAttribution,
		AudioPackClips:   audioPackClips,
	}, nil
}

// readAttribution returns the pack's credits text, cut at maxAttributionBytes.
func readAttribution(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("datapack: read %s: %w", path, err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxAttributionBytes))
	if err != nil {
		return "", fmt.Errorf("datapack: read %s: %w", path, err)
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(raw), "")), nil
}

func readOptionalJSON(path string, target any) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("datapack: read %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return false, fmt.Errorf("datapack: parse %s: %w", path, err)
	}
	return true, nil
}

func loadGrammarDir(dir string) (*domain.GrammarCatalog, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("datapack: read grammar dir %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, nil, nil
	}
	files := make([]domain.GrammarBookFile, 0, len(names))
	for _, name := range names {
		p := filepath.Join(dir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, nil, fmt.Errorf("datapack: read %s: %w", p, err)
		}
		var book domain.GrammarBookFile
		if err := json.Unmarshal(raw, &book); err != nil {
			return nil, nil, fmt.Errorf("datapack: parse %s: %w", p, err)
		}
		files = append(files, book)
	}
	gc, err := domain.NewGrammarCatalog(files...)
	if err != nil {
		return nil, nil, fmt.Errorf("datapack: grammar rules: %w", err)
	}
	return gc, names, nil
}

func loadReadingSources(path string) ([]reading.Source, bool, error) {
	var sources []reading.Source
	ok, err := readOptionalJSON(path, &sources)
	if !ok || err != nil {
		return nil, ok, err
	}
	seen := make(map[string]bool)
	for _, s := range reading.DefaultSources() {
		seen[s.ID] = true
	}
	out := make([]reading.Source, 0, len(sources))
	for i := range sources {
		s := &sources[i]
		s.ID = strings.TrimSpace(s.ID)
		s.Name = strings.TrimSpace(s.Name)
		if s.ID == "" {
			return nil, true, fmt.Errorf("datapack: %s entry %d has empty ID", path, i)
		}
		if seen[s.ID] {
			return nil, true, fmt.Errorf("datapack: %s duplicate or reserved ID %q", path, s.ID)
		}
		if s.Name == "" {
			return nil, true, fmt.Errorf("datapack: %s source %q has empty Name", path, s.ID)
		}
		if !validHTTPSURL(s.URL) || !validHTTPSURL(s.FeedURL) {
			return nil, true, fmt.Errorf("datapack: %s source %q requires https URL and FeedURL", path, s.ID)
		}
		s.Graded = false
		seen[s.ID] = true
		out = append(out, *s)
	}
	return out, true, nil
}

func validHTTPSURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
