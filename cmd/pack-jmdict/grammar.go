package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	grammarExamplesName = "grammar-examples.json"
	tatoebaSource       = "Tatoeba"
	tatoebaLicense      = "CC BY 2.0 FR"
	// grammarExamplesPerPoint keeps each point's pool small and easy to review.
	grammarExamplesPerPoint = 6
	// grammarCandidatesPerPoint bounds memory on very common frames such as です.
	grammarCandidatesPerPoint = 5000
	grammarMinRunes           = 4
	grammarMaxRunes           = 24
	grammarMaxTranslation     = 140
)

// tatoebaText is one Tatoeba sentence with its contributor. The *_detailed
// exports carry the username; the plain ones leave Author empty.
type tatoebaText struct {
	id     int
	text   string
	author string
}

type grammarCandidate struct {
	point int
	jpn   tatoebaText
	runes int
	en    tatoebaText
	zh    tatoebaText
}

// grammarSentenceFiles names the Tatoeba exports the grammar step reads,
// preferring the detailed ones so every sentence can credit its author.
func grammarSentenceFile(dir, lang string) string {
	return pickExistingFile(dir,
		lang+"_sentences_detailed.tsv", lang+"_sentences_detailed.tsv.bz2",
		lang+"_sentences.tsv", lang+"_sentences.tsv.bz2")
}

func hasGrammarTatoebaFiles(dir string) bool {
	if dir == "" {
		return false
	}
	links := pickExistingFile(dir, "links.csv", "links.tsv", "links.tar.bz2")
	return grammarSentenceFile(dir, "jpn") != "" && grammarSentenceFile(dir, "eng") != "" && links != ""
}

// buildGrammarExamples picks Tatoeba sentences for each built-in open grammar
// point: the point's blank must match, the blank must be one of its options,
// the word before the blank must have the part of speech the point names, and
// the sentence must have an English translation. Shorter sentences, and those
// with a Chinese translation too, come first.
func buildGrammarExamples(dir string) ([]domain.GrammarExampleSet, error) {
	og, err := domain.NewOpenGrammar(domain.StarterGrammar, nil)
	if err != nil {
		return nil, err
	}
	points := og.Points()
	skips := make([]*regexp.Regexp, len(points))
	for i, p := range points {
		if p.Def.Skip != "" {
			skips[i] = regexp.MustCompile(p.Def.Skip)
		}
	}

	var candidates []grammarCandidate
	perPoint := make([]int, len(points))
	jpnByID := make(map[int]int32)
	var jpnTexts []tatoebaText
	err = readTatoebaTexts(grammarSentenceFile(dir, "jpn"), func(t tatoebaText) {
		n, ok := grammarEligible(t.text)
		if !ok {
			return
		}
		for i, p := range points {
			if perPoint[i] >= grammarCandidatesPerPoint {
				continue
			}
			_, blank, _, ok := p.Blank(t.text)
			if !ok || !p.HasOption(blank) || (skips[i] != nil && skips[i].MatchString(t.text)) {
				continue
			}
			if _, seen := jpnByID[t.id]; !seen {
				jpnByID[t.id] = int32(len(jpnTexts))
				jpnTexts = append(jpnTexts, t)
			}
			perPoint[i]++
			candidates = append(candidates, grammarCandidate{point: i, jpn: t, runes: n})
		}
	})
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	linksPath := pickExistingFile(dir, "links.csv", "links.tsv", "links.tar.bz2")
	targets, needed, err := loadLinks(linksPath, jpnByID)
	if err != nil {
		return nil, err
	}
	eng, err := loadTatoebaTranslations(grammarSentenceFile(dir, "eng"), needed)
	if err != nil {
		return nil, err
	}
	var cmn map[int]tatoebaText
	if path := grammarSentenceFile(dir, "cmn"); path != "" {
		if cmn, err = loadTatoebaTranslations(path, needed); err != nil {
			return nil, err
		}
	}

	kept := candidates[:0]
	for _, c := range candidates {
		for _, id := range targets[jpnByID[c.jpn.id]] {
			if t, ok := eng[id]; ok && c.en.text == "" {
				c.en = t
			}
			if t, ok := cmn[id]; ok && c.zh.text == "" {
				c.zh = tatoebaText{id: t.id, text: toTraditionalZH(t.text), author: t.author}
			}
		}
		if c.en.text != "" {
			kept = append(kept, c)
		}
	}
	slices.SortStableFunc(kept, func(a, b grammarCandidate) int {
		return cmp.Or(
			cmp.Compare(a.point, b.point),
			cmp.Compare(boolRank(a.zh.text == ""), boolRank(b.zh.text == "")),
			cmp.Compare(a.runes, b.runes),
			cmp.Compare(a.jpn.id, b.jpn.id),
		)
	})

	tok, err := tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
	if err != nil {
		return nil, fmt.Errorf("kagome tokenizer: %w", err)
	}
	sets := make([]domain.GrammarExampleSet, len(points))
	frames := make([]map[string]bool, len(points))
	used := make(map[int]bool)
	for i, p := range points {
		sets[i].Key = p.Def.Key
		frames[i] = map[string]bool{}
	}
	for _, c := range kept {
		set := &sets[c.point]
		if len(set.Examples) >= grammarExamplesPerPoint || used[c.jpn.id] {
			continue
		}
		p := points[c.point]
		before, _, after, _ := p.Blank(c.jpn.text)
		if frames[c.point][before+"\x00"+after] || !partOfSpeechBefore(tok, c.jpn.text, len(before), p.Def.Before) {
			continue
		}
		frames[c.point][before+"\x00"+after] = true
		used[c.jpn.id] = true
		set.Examples = append(set.Examples, domain.GrammarExample{
			JA: c.jpn.text, EN: c.en.text, ZH: c.zh.text,
			Source: tatoebaSource, License: tatoebaLicense,
			ID: c.jpn.id, Author: c.jpn.author,
			ENID: c.en.id, ENAuthor: c.en.author,
			ZHID: c.zh.id, ZHAuthor: c.zh.author,
		})
	}
	out := sets[:0]
	for _, s := range sets {
		if len(s.Examples) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// grammarEligible keeps short, plain sentences that end like a sentence.
func grammarEligible(s string) (int, bool) {
	if s == "" || strings.ContainsAny(s, "[]()（）「」『』【】\t\r\n") {
		return 0, false
	}
	if strings.ContainsFunc(s, func(r rune) bool {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
	}) {
		return 0, false
	}
	n := utf8.RuneCountInString(s)
	if n < grammarMinRunes || n > grammarMaxRunes {
		return 0, false
	}
	return n, true
}

// partOfSpeechBefore reports whether the word holding the character just before
// byte offset pos has one of the parts of speech in want ("動詞", "名詞/一般").
// An empty want accepts any word.
func partOfSpeechBefore(tok *tokenizer.Tokenizer, text string, pos int, want []string) bool {
	if len(want) == 0 {
		return true
	}
	if pos <= 0 {
		return false
	}
	offset := 0
	for _, t := range tok.Tokenize(text) {
		end := offset + len(t.Surface)
		if offset < pos && pos <= end {
			return posMatches(t.POS(), want)
		}
		offset = end
	}
	return false
}

func posMatches(pos, want []string) bool {
	for _, w := range want {
		major, minor, hasMinor := strings.Cut(w, "/")
		if len(pos) == 0 || pos[0] != major {
			continue
		}
		if !hasMinor || (len(pos) > 1 && pos[1] == minor) {
			return true
		}
	}
	return false
}

// readTatoebaTexts streams a per-language export, plain (id, lang, text) or
// detailed (id, lang, text, username, added, modified).
func readTatoebaTexts(path string, fn func(tatoebaText)) error {
	if path == "" {
		return fmt.Errorf("tatoeba sentence export not found")
	}
	rc, err := openCompressedTSV(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer rc.Close()
	return scanLines(rc, func(line string) error {
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			return nil
		}
		id, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil
		}
		t := tatoebaText{id: id, text: strings.TrimSpace(fields[2])}
		if len(fields) > 3 && fields[3] != `\N` {
			t.author = strings.TrimSpace(fields[3])
		}
		if t.text != "" {
			fn(t)
		}
		return nil
	})
}

func loadTatoebaTranslations(path string, needed map[int]struct{}) (map[int]tatoebaText, error) {
	out := make(map[int]tatoebaText)
	err := readTatoebaTexts(path, func(t tatoebaText) {
		if _, want := needed[t.id]; want && utf8.RuneCountInString(t.text) <= grammarMaxTranslation {
			out[t.id] = t
		}
	})
	return out, err
}

func writeGrammarExamplesJSON(path string, sets []domain.GrammarExampleSet) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(sets, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal grammar examples: %w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Rename(tmp, path)
}

// writeGrammarCredits lists every grammar example sentence and its
// translations by Tatoeba ID and contributor, as CC BY 2.0 FR asks.
func writeGrammarCredits(b *strings.Builder, sets []domain.GrammarExampleSet) {
	credit := func(id int, author string) string {
		if author == "" {
			return fmt.Sprintf("#%d", id)
		}
		return fmt.Sprintf("#%d by %s", id, author)
	}
	b.WriteString("\n## Grammar example sentences\n\n")
	b.WriteString("The N5 grammar explanations are written for nihon-go-fsrs (MIT). Their example sentences in `" + grammarExamplesName + "` come from Tatoeba (https://tatoeba.org, CC BY 2.0 FR); each sentence and translation is listed by its Tatoeba sentence number and contributor (https://tatoeba.org/en/sentences/show/<number>).\n")
	for _, s := range sets {
		fmt.Fprintf(b, "\n- `%s`\n", s.Key)
		for _, e := range s.Examples {
			line := "ja " + credit(e.ID, e.Author)
			if e.ENID != 0 {
				line += "; en " + credit(e.ENID, e.ENAuthor)
			}
			if e.ZHID != 0 {
				line += "; zh " + credit(e.ZHID, e.ZHAuthor)
			}
			fmt.Fprintf(b, "  - %s\n", line)
		}
	}
}
