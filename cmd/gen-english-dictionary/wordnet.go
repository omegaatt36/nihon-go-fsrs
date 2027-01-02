package main

import (
	"bufio"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/longbridgeapp/opencc"
)

const (
	maxPhraseWords  = 3
	meaningsPerPart = 3
	partsPerWord    = 3
	rareShare       = 20
)

var partNames = map[byte]string{'n': "名", 'v': "動", 'a': "形", 'r': "副"}

var specimenTopics = map[string]bool{"05": true, "08": true, "20": true, "27": true}

type synset struct {
	offset string
	part   byte
}

type sense struct {
	synset
	number   int
	uses     int
	specimen bool
	name     string
}

var plainWord = regexp.MustCompile(`^[a-z]+(?:['-][a-z]+)*$`)

func usable(lemma string) bool {
	parts := strings.Fields(lemma)
	return len(parts) <= maxPhraseWords && len([]rune(lemma)) > 1 && !slices.ContainsFunc(parts, func(p string) bool { return !plainWord.MatchString(p) })
}

func eachLine(path string, read func(line string) error) error {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer func() { _ = f.Close() }()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if err := read(lines.Text()); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

var usageMark = regexp.MustCompile(`\((?:a|p|ip)\)$`)

func readNames(dir string) (map[string]map[string]string, error) {
	names := map[string]map[string]string{}
	for _, file := range []string{"data.noun", "data.adj"} {
		err := eachLine(filepath.Join(dir, file), func(line string) error {
			fields := strings.Fields(line)
			if strings.HasPrefix(line, " ") || len(fields) < 4 {
				return nil
			}
			count, err := strconv.ParseInt(fields[3], 16, 32)
			if err != nil {
				return fmt.Errorf("count the words of %s: %w", fields[0], err)
			}
			for i := range int(count) {
				word := strings.ReplaceAll(usageMark.ReplaceAllString(fields[4+2*i], ""), "_", " ")
				if lower := strings.ToLower(word); lower != word {
					if names[lower] == nil {
						names[lower] = map[string]string{}
					}
					names[lower][fields[0]] = word
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return names, nil
}

func spelling(lemma string, senses []sense) string {
	for _, s := range senses {
		if s.name == "" {
			return lemma
		}
	}
	return senses[0].name
}

func readSenses(dir string) (map[string][]sense, error) {
	names, err := readNames(dir)
	if err != nil {
		return nil, err
	}
	out := map[string][]sense{}
	err = eachLine(filepath.Join(dir, "index.sense"), func(line string) error {
		fields := strings.Fields(line)
		key, kind, ok := strings.Cut(fields[0], "%")
		if !ok || len(fields) != 4 {
			return fmt.Errorf("unexpected sense %q", line)
		}
		lemma := strings.ReplaceAll(key, "_", " ")
		if !usable(lemma) {
			return nil
		}
		number, err1 := strconv.Atoi(fields[2])
		uses, err2 := strconv.Atoi(fields[3])
		if err := errors.Join(err1, err2); err != nil {
			return fmt.Errorf("read sense %q: %w", line, err)
		}
		s := sense{synset{fields[1], map[byte]byte{'1': 'n', '2': 'v', '3': 'a', '4': 'r', '5': 'a'}[kind[0]]}, number, uses, false, names[lemma][fields[1]]}
		s.specimen = s.part == 'n' && uses == 0 && specimenTopics[kind[2:4]]
		if s.name != "" && uses == 0 {
			return nil
		}
		out[lemma] = append(out[lemma], s)
		return nil
	})
	return out, err
}

func readCOW(path string, taiwan *opencc.OpenCC) (map[synset][]string, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("open the Chinese Open Wordnet: %w", err)
	}
	defer func() { _ = f.Close() }()
	out := map[synset][]string{}
	decoder := xml.NewDecoder(f)
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			for at, words := range out {
				out[at] = inTaiwan(words)
			}
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read the Chinese Open Wordnet: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "LexicalEntry" {
			continue
		}
		var entry struct {
			Lemma struct {
				Text string `xml:"writtenForm,attr"`
			}
			Sense []struct {
				Synset string `xml:"synset,attr"`
			}
		}
		if err := decoder.DecodeElement(&entry, &start); err != nil {
			return nil, fmt.Errorf("read a word of the Chinese Open Wordnet: %w", err)
		}
		word, err := taiwan.Convert(strings.TrimSpace(entry.Lemma.Text))
		if err != nil {
			return nil, fmt.Errorf("convert %q: %w", entry.Lemma.Text, err)
		}
		for _, s := range entry.Sense {
			id := strings.Split(s.Synset, "-")
			if len(id) != 3 {
				return nil, fmt.Errorf("unexpected synset %q", s.Synset)
			}
			part := id[2][0]
			if part == 's' {
				part = 'a'
			}
			at := synset{id[1], part}
			out[at] = append(out[at], word)
		}
	}
}

func readIrregular(dir string, known map[string]bool) ([]byte, error) {
	forms := map[string]string{}
	for _, part := range []string{"verb", "noun", "adj", "adv"} {
		err := eachLine(filepath.Join(dir, part+".exc"), func(line string) error {
			fields := strings.Fields(strings.ReplaceAll(line, "_", " "))
			if len(fields) < 2 || forms[fields[0]] != "" || !usable(fields[0]) || fields[0] == fields[1] {
				return nil
			}
			if known[fields[1]] {
				forms[fields[0]] = fields[1]
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var out []byte
	for _, form := range slices.Sorted(maps.Keys(forms)) {
		out = fmt.Appendf(out, "%s\t%s\n", form, forms[form])
	}
	return out, nil
}

func onlySpecimens(senses []sense) bool {
	return !slices.ContainsFunc(senses, func(s sense) bool { return !s.specimen })
}

type partGloss struct {
	part  byte
	uses  int
	words map[string]float64
	order []string
}

func commonness(chinese map[synset][]string) map[string]float64 {
	uses := map[string]float64{}
	for _, words := range chinese {
		for _, word := range words {
			uses[word]++
		}
	}
	for word, n := range uses {
		uses[word] = 1 + math.Log2(n)/2
		switch utf8.RuneCountInString(word) {
		case 1:
			uses[word] /= 4
		case 2:
		case 3:
			uses[word] *= .9
		default:
			uses[word] *= .7
		}
	}
	return uses
}

func gloss(senses []sense, chinese map[synset][]string, common map[string]float64) string {
	parts := map[byte]*partGloss{}
	total := 0
	for _, s := range senses {
		total += s.uses
		p := parts[s.part]
		if p == nil {
			p = &partGloss{part: s.part, words: map[string]float64{}}
			parts[s.part] = p
		}
		p.uses += s.uses
		for _, word := range chinese[s.synset] {
			if _, seen := p.words[word]; !seen {
				p.order = append(p.order, word)
			}
			p.words[word] += (math.Log2(1+float64(s.uses)) + 1/float64(s.number)) * common[word]
		}
	}
	ranked := slices.SortedFunc(maps.Values(parts), func(a, b *partGloss) int {
		return cmp.Or(cmp.Compare(b.uses, a.uses), cmp.Compare(strings.IndexByte("nvar", a.part), strings.IndexByte("nvar", b.part)))
	})
	var out []string
	for _, p := range ranked {
		if len(p.order) == 0 || len(out) == partsPerWord || len(out) > 0 && p.uses*rareShare < total {
			continue
		}
		out = append(out, "["+partNames[p.part]+"] "+strings.Join(p.best(), "；"))
	}
	return strings.Join(out, "; ")
}

func (p *partGloss) best() []string {
	slices.SortStableFunc(p.order, func(a, b string) int { return cmp.Compare(p.words[b], p.words[a]) })
	var out []string
	same := map[string]bool{}
	for _, word := range p.order {
		if stem := strings.TrimRight(word, "的地"); !same[stem] && len(out) < meaningsPerPart {
			same[stem] = true
			out = append(out, word)
		}
	}
	return out
}
