package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/longbridgeapp/opencc"
)

type config struct {
	wordnet string
	cow     string
	cmudict string
	out     string
}

func main() {
	var c config
	flag.StringVar(&c.wordnet, "wordnet", "", "directory of the Princeton WordNet 3.0 database files")
	flag.StringVar(&c.cow, "cow", "", "path to cow-1.1.xml of the Chinese Open Wordnet")
	flag.StringVar(&c.cmudict, "cmudict", "", "path to cmudict.dict of the CMU Pronouncing Dictionary")
	flag.StringVar(&c.out, "out", filepath.Join("cmd", "english-web", "dictionary"), "directory receiving words.tsv and irregular.tsv")
	flag.Parse()
	if err := run(c, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "gen-english-dictionary: %v\n", err)
		os.Exit(1)
	}
}

func run(c config, log io.Writer) error {
	senses, err := readSenses(c.wordnet)
	if err != nil {
		return err
	}
	taiwan, err := opencc.New("s2twp")
	if err != nil {
		return fmt.Errorf("load the Taiwan wording: %w", err)
	}
	chinese, err := readCOW(c.cow, taiwan)
	if err != nil {
		return err
	}
	sounds, err := readSounds(c.cmudict)
	if err != nil {
		return err
	}
	common := commonness(chinese)
	var words bytes.Buffer
	known, explained := map[string]bool{}, 0
	for _, word := range slices.Sorted(maps.Keys(senses)) {
		meaning := gloss(senses[word], chinese, common)
		ipa := sounds.ipa(word)
		unsaid := ipa == "" || strings.Contains(word, " ")
		if unsaid && (meaning == "" || onlySpecimens(senses[word])) {
			continue
		}
		if meaning != "" {
			explained++
		}
		known[word] = true
		fmt.Fprintf(&words, "%s\t%s\t%s\n", spelling(word, senses[word]), ipa, meaning)
	}
	irregular, err := readIrregular(c.wordnet, known)
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{"words.tsv": words.Bytes(), "irregular.tsv": irregular} {
		if err := os.WriteFile(filepath.Join(c.out, name), data, 0o600); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	_, err = fmt.Fprintf(log, "%d words, %d with Chinese, %d bytes\n", len(known), explained, words.Len())
	return err
}
