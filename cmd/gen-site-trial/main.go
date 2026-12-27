// Command gen-site-trial writes the questions of the website's trial round from
// the rules and kanji of the on'yomi drill, so the two never disagree.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// trialRules are the rules the round teaches: the two that need no Taiwanese
// and hold almost always.
var trialRules = []string{"n", "ng"}

type text struct {
	EN   string `json:"en"`
	ZhTW string `json:"zh-TW"`
}

type rule struct {
	ID    string  `json:"id"`
	From  text    `json:"from"`
	To    text    `json:"to"`
	Text  text    `json:"text"`
	Kanji []kanji `json:"kanji"`
}

type kanji struct {
	Char        string `json:"char"`
	Traditional string `json:"traditional,omitempty"`
	Zhuyin      string `json:"zhuyin"`
	Pinyin      string `json:"pinyin"`
	// Options holds the right reading first.
	Options     []string `json:"options"`
	Word        string   `json:"word"`
	WordReading string   `json:"wordReading"`
}

func main() {
	out := flag.String("out", "site/trial.json", "file to write")
	flag.Parse()
	if err := write(*out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write(path string) error {
	data, err := generate()
	if err != nil {
		return fmt.Errorf("generate the trial: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write the trial: %w", err)
	}
	return nil
}

func generate() ([]byte, error) {
	rules := make([]rule, 0, len(trialRules))
	for _, id := range trialRules {
		r, ok := domain.OnyomiRuleByID(id)
		if !ok {
			return nil, fmt.Errorf("no rule %q", id)
		}
		rules = append(rules, trialRule(r))
	}
	data, err := json.MarshalIndent(rules, "", " ")
	if err != nil {
		return nil, fmt.Errorf("encode rules: %w", err)
	}
	return append(data, '\n'), nil
}

func trialRule(r domain.OnyomiRule) rule {
	out := rule{ID: r.ID, From: text{r.FromEN, r.From}, To: text{r.ToEN, r.To}, Text: text{r.TextEN, r.Text}}
	for _, k := range r.Kanji() {
		// The round has no place to explain an exception.
		if !r.Follows(k) {
			continue
		}
		out.Kanji = append(out.Kanji, kanji{
			Char: k.Char, Traditional: k.Traditional,
			Zhuyin: domain.Zhuyin(k.Pinyin), Pinyin: k.Pinyin,
			Options: r.Options(k),
			Word:    k.Word, WordReading: k.WordReading,
		})
	}
	return out
}
