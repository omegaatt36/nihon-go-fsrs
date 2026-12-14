package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const kanjidicDefaultURL = "http://ftp.edrdg.org/pub/Nihongo/kanjidic2.xml.gz"

// kanjiMeaningLimit caps the English glosses joined into Kanji.MeaningEN.
const kanjiMeaningLimit = 3

// kdCharacter is the part of a KANJIDIC2 <character> the pack uses. The EDRDG
// licence excludes fields from other contributors (SKIP codes among them), so
// only the literal, stroke count, old JLPT level, Japanese readings and
// English meanings are read.
type kdCharacter struct {
	Literal string `xml:"literal"`
	Misc    struct {
		StrokeCount []int `xml:"stroke_count"`
		Freq        int   `xml:"freq"`
		JLPT        int   `xml:"jlpt"`
	} `xml:"misc"`
	Groups []struct {
		Readings []struct {
			Type  string `xml:"r_type,attr"`
			Value string `xml:",chardata"`
		} `xml:"reading"`
		Meanings []struct {
			Lang  string `xml:"m_lang,attr"`
			Value string `xml:",chardata"`
		} `xml:"meaning"`
	} `xml:"reading_meaning>rmgroup"`
}

// kanjiLevel maps KANJIDIC2's pre-2010 JLPT levels (4 easiest) onto N5-N1.
// The old lists had no N3 split, so old level 2 maps to N2 and N3 stays empty.
func kanjiLevel(old int) (domain.JLPTLevel, bool) {
	switch old {
	case 4:
		return domain.LevelN5, true
	case 3:
		return domain.LevelN4, true
	case 2:
		return domain.LevelN2, true
	case 1:
		return domain.LevelN1, true
	default:
		return "", false
	}
}

func (c kdCharacter) toKanji() (domain.Kanji, bool) {
	level, ok := kanjiLevel(c.Misc.JLPT)
	if !ok || !domain.IsKanjiChar(c.Literal) {
		return domain.Kanji{}, false
	}
	k := domain.Kanji{Char: c.Literal, Level: level}
	if len(c.Misc.StrokeCount) > 0 {
		k.Strokes = c.Misc.StrokeCount[0]
	}
	var meanings []string
	for _, g := range c.Groups {
		for _, r := range g.Readings {
			v := strings.TrimSpace(r.Value)
			switch r.Type {
			case "ja_on":
				k.On = appendUnique(k.On, v)
			case "ja_kun":
				k.Kun = appendUnique(k.Kun, v)
			}
		}
		for _, m := range g.Meanings {
			if m.Lang == "" || m.Lang == "en" {
				meanings = appendUnique(meanings, strings.TrimSpace(m.Value))
			}
		}
	}
	if len(meanings) > kanjiMeaningLimit {
		meanings = meanings[:kanjiMeaningLimit]
	}
	k.MeaningEN = strings.Join(meanings, "; ")
	return k, k.HasReading()
}

func appendUnique(list []string, v string) []string {
	if v == "" || slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

func loadKanjidic(path string) ([]domain.Kanji, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open kanjidic %s: %w", path, err)
	}
	defer f.Close()

	var r io.Reader = bufio.NewReaderSize(f, 256*1024)
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, fmt.Errorf("open gzip %s: %w", path, err)
		}
		defer gz.Close()
		r = gz
	}
	return parseKanjidic(r)
}

// parseKanjidic returns the KANJIDIC2 characters that carry a JLPT level and a
// Japanese reading, easiest level first, then by frequency rank.
func parseKanjidic(r io.Reader) ([]domain.Kanji, error) {
	dec := xml.NewDecoder(r)
	type ranked struct {
		kanji domain.Kanji
		freq  int
	}
	var out []ranked
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode kanjidic XML: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "character" {
			continue
		}
		var c kdCharacter
		if err := dec.DecodeElement(&c, &start); err != nil {
			return nil, fmt.Errorf("decode character: %w", err)
		}
		if k, ok := c.toKanji(); ok {
			out = append(out, ranked{k, c.Misc.Freq})
		}
	}
	// Unranked characters (freq 0) go after ranked ones of the same level.
	rank := func(freq int) int {
		if freq == 0 {
			return 1 << 30
		}
		return freq
	}
	slices.SortStableFunc(out, func(a, b ranked) int {
		if d := levelOrder(a.kanji.Level) - levelOrder(b.kanji.Level); d != 0 {
			return d
		}
		return rank(a.freq) - rank(b.freq)
	})
	kanji := make([]domain.Kanji, len(out))
	for i, r := range out {
		kanji[i] = r.kanji
	}
	return kanji, nil
}

func levelOrder(l domain.JLPTLevel) int {
	for i, want := range []domain.JLPTLevel{domain.LevelN5, domain.LevelN4, domain.LevelN3, domain.LevelN2, domain.LevelN1} {
		if l == want {
			return i
		}
	}
	return 5
}

func writeKanjiJSON(path string, kanji []domain.Kanji) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(kanji, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal kanji: %w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Rename(tmp, path)
}

func kanjiLevelCounts(kanji []domain.Kanji) map[domain.JLPTLevel]int {
	counts := make(map[domain.JLPTLevel]int, 5)
	for _, k := range kanji {
		counts[k.Level]++
	}
	return counts
}
