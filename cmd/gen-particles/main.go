package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func main() {
	dataDir := flag.String("data-dir", filepath.Join("tmp", "data-pack"), "data pack directory containing words.json and receiving particles.json")
	flag.Parse()

	wordsPath := filepath.Join(*dataDir, "words.json")
	raw, err := os.ReadFile(wordsPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", wordsPath, err)
		os.Exit(1)
	}
	var words []domain.Word
	if err := json.Unmarshal(raw, &words); err != nil {
		fmt.Fprintf(os.Stderr, "parse %s: %v\n", wordsPath, err)
		os.Exit(1)
	}

	t, err := tokenizer.New(ipa.Dict())
	if err != nil {
		fmt.Fprintf(os.Stderr, "kagome tokenizer: %v\n", err)
		os.Exit(1)
	}

	sentences := make([]domain.ParticleSentence, 0, len(words))
	skipped := 0
	for _, w := range words {
		if w.ExampleJP == "" {
			continue
		}
		s, ok := pickParticleBlank(t, w.ItemKey(), w.Level, w.ExampleJP, w.ExampleEN)
		if !ok {
			skipped++
			continue
		}
		sentences = append(sentences, s)
	}

	outPath := filepath.Join(*dataDir, "particles.json")
	if err := emit(outPath, sentences); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d entries, %d words skipped: no eligible particle)\n",
		outPath, len(sentences), skipped)
}

// targetParticles is the drill's blankable set. Excluded on purpose: の (structural),
// か and や, sentence-final mood particles, conjunctions, and compound particles.
func targetParticles() map[string]struct{} {
	out := make(map[string]struct{}, len(domain.ParticleOptions))
	for _, p := range domain.ParticleOptions {
		out[p] = struct{}{}
	}
	return out
}

type tok struct {
	surface string
	pos     [4]string // first four POS features, padded with ""
	offset  int
	isPart  bool
}

// analyze records byte offsets by accumulating surface lengths. Kagome surfaces
// concatenate back to the input exactly, so offsets index the original string.
func analyze(t *tokenizer.Tokenizer, s string) []tok {
	out := make([]tok, 0, 16)
	off := 0
	for _, tkn := range t.Analyze(s, tokenizer.Normal) {
		if tkn.Class == tokenizer.DUMMY { // BOS/EOS markers
			continue
		}
		features := tkn.POS()
		var pos [4]string
		copy(pos[:], features)
		out = append(out, tok{
			surface: tkn.Surface,
			pos:     pos,
			offset:  off,
			isPart:  pos[0] == "助詞",
		})
		off += len(tkn.Surface)
	}
	return out
}

// pickParticleBlank blanks the first eligible particle occurrence. Ineligible:
// ruby-marked sentences, particles adjacent to another particle, sentence-initial ones.
func pickParticleBlank(t *tokenizer.Tokenizer, key string, level domain.JLPTLevel, sentence, translation string) (domain.ParticleSentence, bool) {
	if strings.Contains(sentence, "[") {
		return domain.ParticleSentence{}, false
	}
	tokens := analyze(t, sentence)
	targets := targetParticles()
	for i, tkn := range tokens {
		if !tkn.isPart {
			continue
		}
		if _, ok := targets[tkn.surface]; !ok {
			continue
		}
		if i == 0 || tokens[i-1].isPart {
			continue
		}
		if i+1 < len(tokens) && tokens[i+1].isPart {
			continue
		}
		return domain.ParticleSentence{
			Key:         key,
			Level:       level,
			Prefix:      sentence[:tkn.offset],
			Answer:      tkn.surface,
			Suffix:      sentence[tkn.offset+len(tkn.surface):],
			Translation: translation,
		}, true
	}
	return domain.ParticleSentence{}, false
}

func emit(path string, sentences []domain.ParticleSentence) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(sentences, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}
