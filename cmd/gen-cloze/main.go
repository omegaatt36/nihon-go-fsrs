// Command gen-cloze derives the example-sentence cloze JSON data pack from
// a vocabulary words.json file — no .apkg files, no tokenization: the headword
// itself is the blank, so plain string splitting suffices.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func main() {
	dataDir := flag.String("data-dir", filepath.Join("tmp", "data-pack"), "data pack directory containing words.json and receiving cloze.json")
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

	sentences := make([]domain.ClozeSentence, 0, len(words))
	skipped := 0
	for _, w := range words {
		s, ok := pickClozeBlank(w)
		if !ok {
			skipped++
			continue
		}
		sentences = append(sentences, s)
	}

	outPath := filepath.Join(*dataDir, "cloze.json")
	if err := emit(outPath, sentences); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d entries, %d words skipped)\n",
		outPath, len(sentences), skipped)
}

// pickClozeBlank blanks the entry's headword inside its own example sentence.
// The kanji spelling is preferred; kana-only entries fall back to their reading.
func pickClozeBlank(w domain.Word) (domain.ClozeSentence, bool) {
	if w.ExampleJP == "" || w.ExampleEN == "" {
		return domain.ClozeSentence{}, false
	}
	// Bracketed markup is either furigana annotation or source-deck metadata
	// ([0][名], ①) — both survive as visible junk in a cloze prompt, so the
	// whole sentence is ineligible rather than partially normalized.
	if strings.ContainsAny(w.ExampleJP, "[（(") {
		return domain.ClozeSentence{}, false
	}

	answer, isKanji := w.Kanji, true
	if utf8.RuneCountInString(answer) < minAnswerRunes || strings.Count(w.ExampleJP, answer) != 1 {
		answer, isKanji = w.Kana, false
	}
	// A sub-minimum or multiply-occurring kana form makes the ◯ ambiguous or
	// trivially guessable from grammar alone.
	if utf8.RuneCountInString(answer) < minAnswerRunes || strings.Count(w.ExampleJP, answer) != 1 {
		return domain.ClozeSentence{}, false
	}

	i := strings.Index(w.ExampleJP, answer)
	return domain.ClozeSentence{
		Key:         w.ItemKey(),
		Level:       w.Level,
		Prefix:      w.ExampleJP[:i],
		Answer:      answer,
		Suffix:      w.ExampleJP[i+len(answer):],
		KanjiBlank:  isKanji,
		Translation: w.ExampleEN,
	}, true
}

// minAnswerRunes keeps one-mora blanks out of the pool: a lone は or が in the
// blank reads as a particle question and teaches nothing about the headword.
const minAnswerRunes = 2

func emit(path string, sentences []domain.ClozeSentence) error {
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
