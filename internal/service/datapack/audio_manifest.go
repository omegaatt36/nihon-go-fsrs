package datapack

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	audioManifestFile    = "audio-manifest.json"
	audioAttributionFile = "ATTRIBUTION.audio.md"
)

func loadAudioManifest(audioDir string) (*domain.AudioManifest, error) {
	path := filepath.Join(audioDir, audioManifestFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("datapack: read %s: %w", path, err)
	}
	m, err := domain.ParseAudioManifest(raw)
	if err != nil {
		return nil, fmt.Errorf("datapack: parse %s: %w", path, err)
	}
	return m, nil
}

func applyAudioManifest(words []domain.Word, kanaAudio map[string]string, manifest *domain.AudioManifest, audioDir string) ([]domain.Word, map[string]string) {
	outWords := slices.Clone(words)
	var cleared int
	for i := range outWords {
		w := &outWords[i]
		if w.Audio != "" {
			if !audioFileExists(audioDir, w.Audio) {
				if ref, ok := manifest.LookupWord(w.Kanji, w.Kana, w.Pitch); ok {
					w.Audio = ref
				} else {
					w.Audio = ""
					cleared++
				}
			}
		} else if ref, ok := manifest.LookupWord(w.Kanji, w.Kana, w.Pitch); ok {
			w.Audio = ref
		}

		if w.ExampleJP != "" {
			if ref, ok := manifest.LookupExample(w.ExampleJP); ok {
				w.ExampleAudio = ref
			}
		}
		if ref, text, ok := manifest.LookupWordDemo(w.Kanji, w.Kana, w.Pitch); ok {
			w.PitchDemoAudio = ref
			w.PitchDemoText = text
		}
	}
	if cleared > 0 {
		slog.Info("cleared legacy word audio references missing from manifest-backed audio directory", "cleared", cleared)
	}

	outKana := make(map[string]string, len(domain.All))
	for _, k := range domain.All {
		if legacy := kanaAudio[k.Hiragana]; legacy != "" && audioFileExists(audioDir, kanaRelPath(legacy)) {
			outKana[k.Hiragana] = legacy
			continue
		}
		if ref, ok := manifest.LookupKana(k.Hiragana); ok {
			outKana[k.Hiragana] = ref
		}
	}
	for k, v := range kanaAudio {
		if _, exists := outKana[k]; exists || v == "" {
			continue
		}
		if audioFileExists(audioDir, kanaRelPath(v)) {
			outKana[k] = v
		}
	}
	return outWords, outKana
}

func kanaRelPath(ref string) string {
	if strings.Contains(ref, "/") {
		return ref
	}
	return "kana/" + ref
}

func audioFileExists(audioDir, ref string) bool {
	if audioDir == "" || ref == "" {
		return false
	}
	cleaned, ok := cleanAudioRelPath(ref)
	if !ok {
		return false
	}
	info, err := os.Stat(filepath.Join(audioDir, filepath.FromSlash(cleaned)))
	return err == nil && !info.IsDir()
}
