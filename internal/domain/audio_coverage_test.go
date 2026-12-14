package domain_test

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestKanaAudioCoversEveryKana(t *testing.T) {
	ka := make(map[string]string, len(domain.All))
	for _, k := range domain.All {
		ka[k.Hiragana] = k.Romaji + ".mp3"
	}
	cat := domain.NewCatalog(nil, nil, nil, ka, nil)
	tables := map[string][]domain.Kana{
		"Gojuon":    domain.Gojuon,
		"Dakuon":    domain.Dakuon,
		"Handakuon": domain.Handakuon,
		"Yoon":      domain.Yoon,
		"Gaikoku":   domain.Gaikoku,
	}

	for name, table := range tables {
		for _, k := range table {
			got := cat.KanaAudioFile(k.Hiragana)
			if got == "" || !strings.HasPrefix(got, "kana/") {
				t.Errorf("%s: %s (%s) KanaAudioFile = %q, want kana/ clip", name, k.Hiragana, k.Romaji, got)
			}
		}
	}

	if got := domain.DefaultCatalog().KanaAudioFile("あ"); got != "" {
		t.Errorf("DefaultCatalog.KanaAudioFile(あ) = %q, want empty", got)
	}
}

func TestStarterWordsHaveValidMetadata(t *testing.T) {
	if len(domain.StarterWords) == 0 {
		t.Fatal("StarterWords is empty")
	}
	for _, w := range domain.StarterWords {
		if w.Kanji == "" || w.Kana == "" || !w.Level.Valid() || !strings.HasPrefix(w.Simple, "[") {
			t.Errorf("starter word %+v missing metadata", w)
		}
		if w.Audio != "" {
			t.Errorf("starter word %+v unexpectedly ships audio %q", w, w.Audio)
		}
	}
}
