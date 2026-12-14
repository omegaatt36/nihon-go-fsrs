package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type jlptRow struct {
	Expression string
	Reading    string
	Meaning    string
	Level      domain.JLPTLevel
}

type jlptLevelSpec struct {
	filename string
	level    domain.JLPTLevel
}

// Ordered easiest-first so words appearing in multiple bands stay in the
// earliest level they are taught.
var jlptFiles = []jlptLevelSpec{
	{filename: "n5.csv", level: domain.LevelN5},
	{filename: "n4.csv", level: domain.LevelN4},
	{filename: "n3.csv", level: domain.LevelN3},
	{filename: "n2.csv", level: domain.LevelN2},
	{filename: "n1.csv", level: domain.LevelN1},
}

func hasJLPTFiles(dir string) bool {
	if dir == "" {
		return false
	}
	for _, spec := range jlptFiles {
		if _, err := os.Stat(filepath.Join(dir, spec.filename)); err == nil {
			return true
		}
	}
	return false
}

func loadJLPTDir(dir string) ([]jlptRow, error) {
	var rows []jlptRow
	for _, spec := range jlptFiles {
		p := filepath.Join(dir, spec.filename)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		levelRows, err := readJLPTCSV(p, spec.level)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		rows = append(rows, levelRows...)
	}
	return rows, nil
}

func readJLPTCSV(path string, level domain.JLPTLevel) ([]jlptRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cr := csv.NewReader(f)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	header, err := cr.Read()
	if err == io.EOF {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}

	exprCol, readCol, meanCol, isHeader := detectJLPTColumns(header)
	var rows []jlptRow
	if !isHeader {
		if row, ok := parseJLPTRecord(header, exprCol, readCol, meanCol, level); ok {
			rows = append(rows, row)
		}
	}

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if row, ok := parseJLPTRecord(rec, exprCol, readCol, meanCol, level); ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func detectJLPTColumns(cols []string) (exprCol, readCol, meanCol int, isHeader bool) {
	exprCol, readCol, meanCol = 0, 1, 2
	for i, c := range cols {
		name := strings.ToLower(strings.TrimSpace(c))
		switch name {
		case "expression", "kanji", "word", "vocab", "japanese":
			exprCol = i
			isHeader = true
		case "reading", "kana", "furigana":
			readCol = i
			isHeader = true
		case "meaning", "gloss", "english", "definition", "translation":
			meanCol = i
			isHeader = true
		}
	}
	return exprCol, readCol, meanCol, isHeader
}

func parseJLPTRecord(rec []string, exprCol, readCol, meanCol int, level domain.JLPTLevel) (jlptRow, bool) {
	get := func(i int) string {
		if i < 0 || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	expr := get(exprCol)
	reading := get(readCol)
	meaning := get(meanCol)
	if expr == "" && reading == "" {
		return jlptRow{}, false
	}
	if reading == "" {
		reading = expr
	}
	return jlptRow{
		Expression: expr,
		Reading:    reading,
		Meaning:    meaning,
		Level:      level,
	}, true
}

type buildStats struct {
	CSVRows       int
	JMdictMatched int
	CSVFallback   int
	Skipped       int
}

func buildWordsFromJLPT(idx *jmIndex, rows []jlptRow, lang string) ([]domain.Word, buildStats) {
	words := make([]domain.Word, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	var stats buildStats
	stats.CSVRows = len(rows)

	for _, row := range rows {
		entry, kanji, kana, ok := idx.match(row.Expression, row.Reading)
		var w domain.Word
		if ok {
			stats.JMdictMatched++
			w = buildWordFromEntry(entry, kanji, kana, row.Meaning, row.Level, lang)
		} else if row.Meaning != "" {
			stats.CSVFallback++
			fallbackKanji := row.Expression
			if fallbackKanji == "" {
				fallbackKanji = row.Reading
			}
			fallbackKana := row.Reading
			if parts := splitReadingVariants(fallbackKana); len(parts) > 0 {
				fallbackKana = parts[0]
			}
			w = buildWordFromEntry(nil, fallbackKanji, fallbackKana, row.Meaning, row.Level, lang)
		} else {
			stats.Skipped++
			continue
		}

		key := w.ItemKey()
		if seen[key] {
			continue
		}
		seen[key] = true
		words = append(words, w)
	}
	return words, stats
}
