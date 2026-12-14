package main

import (
	"archive/tar"
	"bufio"
	"compress/bzip2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"
	opencc "github.com/longbridgeapp/opencc"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type tatoebaSentence struct {
	id          int
	jp          string
	tr          string
	runes       int
	hasParticle bool
}

type tatoebaMatcher struct {
	sentences []tatoebaSentence
	termIndex map[string][]int32
	used      []bool
}

var targetParticlesSet = sync.OnceValue(func() map[string]struct{} {
	out := make(map[string]struct{}, len(domain.ParticleOptions))
	for _, p := range domain.ParticleOptions {
		out[p] = struct{}{}
	}
	return out
})

var tradConverter = sync.OnceValue(func() *opencc.OpenCC {
	c, err := opencc.New("s2twp")
	if err != nil {
		return nil
	}
	return c
})

func toTraditionalZH(s string) string {
	c := tradConverter()
	if c == nil || s == "" {
		return s
	}
	out, err := c.Convert(s)
	if err != nil {
		return s
	}
	return out
}

func hasTatoebaFiles(dir string) bool {
	if dir == "" {
		return false
	}
	hasJP := fileExists(filepath.Join(dir, "jpn_sentences.tsv")) || fileExists(filepath.Join(dir, "jpn_sentences.tsv.bz2"))
	hasLinks := fileExists(filepath.Join(dir, "links.csv")) || fileExists(filepath.Join(dir, "links.tsv")) || fileExists(filepath.Join(dir, "links.tar.bz2"))
	hasEng := fileExists(filepath.Join(dir, "eng_sentences.tsv")) || fileExists(filepath.Join(dir, "eng_sentences.tsv.bz2"))
	return hasJP && hasLinks && hasEng
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func loadTatoebaMatcher(dir, lang string) (*tatoebaMatcher, error) {
	translated, err := loadTranslatedTatoeba(dir, lang)
	if err != nil {
		return nil, err
	}

	t, err := tokenizer.New(ipa.Dict())
	if err != nil {
		return nil, fmt.Errorf("kagome tokenizer: %w", err)
	}

	m := &tatoebaMatcher{
		sentences: translated,
		termIndex: make(map[string][]int32, len(translated)*2),
		used:      make([]bool, len(translated)),
	}
	m.indexAll(t)
	return m, nil
}

func loadTranslatedTatoeba(dir, lang string) ([]tatoebaSentence, error) {
	jpnPath := pickExistingFile(dir, "jpn_sentences.tsv", "jpn_sentences.tsv.bz2")
	linksPath := pickExistingFile(dir, "links.csv", "links.tsv", "links.tar.bz2")
	engPath := pickExistingFile(dir, "eng_sentences.tsv", "eng_sentences.tsv.bz2")
	if jpnPath == "" || linksPath == "" || engPath == "" {
		return nil, fmt.Errorf("tatoeba directory %s missing jpn, links, or eng archive", dir)
	}

	rawJP, jpnByID, err := loadEligibleJapanese(jpnPath)
	if err != nil {
		return nil, err
	}

	jpnToTargets, neededTargets, err := loadLinks(linksPath, jpnByID)
	if err != nil {
		return nil, err
	}

	engTexts, err := loadTranslations(engPath, neededTargets)
	if err != nil {
		return nil, err
	}

	var cmnTexts map[int]string
	if lang == "zh-TW" {
		if cmnPath := pickExistingFile(dir, "cmn_sentences.tsv", "cmn_sentences.tsv.bz2"); cmnPath != "" {
			cmnTexts, err = loadTranslations(cmnPath, neededTargets)
			if err != nil {
				return nil, err
			}
		}
	}

	translated := make([]tatoebaSentence, 0, len(rawJP)/2)
	for i, s := range rawJP {
		targets := jpnToTargets[i]
		if len(targets) == 0 {
			continue
		}
		tr := pickBestTranslation(targets, cmnTexts, engTexts, lang)
		if tr == "" {
			continue
		}
		translated = append(translated, tatoebaSentence{
			id:    s.id,
			jp:    s.jp,
			tr:    tr,
			runes: s.runes,
		})
	}
	return translated, nil
}

func pickExistingFile(dir string, names ...string) string {
	for _, n := range names {
		p := filepath.Join(dir, n)
		if fileExists(p) {
			return p
		}
	}
	return ""
}

type rawJPSentence struct {
	id    int
	jp    string
	runes int
}

func loadEligibleJapanese(path string) ([]rawJPSentence, map[int]int32, error) {
	rc, err := openCompressedTSV(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer rc.Close()

	var out []rawJPSentence
	byID := make(map[int]int32, 150000)

	err = scanLines(rc, func(line string) error {
		idStr, rest, ok := strings.Cut(line, "\t")
		if !ok {
			return nil
		}
		_, text, ok := strings.Cut(rest, "\t")
		if !ok {
			return nil
		}
		text = strings.TrimSpace(text)
		n, eligible := checkEligibleJapanese(text)
		if !eligible {
			return nil
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return nil
		}
		byID[id] = int32(len(out))
		out = append(out, rawJPSentence{id: id, jp: text, runes: n})
		return nil
	})
	return out, byID, err
}

func checkEligibleJapanese(s string) (int, bool) {
	if s == "" || strings.ContainsAny(s, "[]()（）「」『』【】\t\r\n") {
		return 0, false
	}
	if strings.ContainsFunc(s, func(r rune) bool {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
	}) {
		return 0, false
	}
	n := utf8.RuneCountInString(s)
	if n < 6 || n > 40 {
		return 0, false
	}
	last, _ := utf8.DecodeLastRuneInString(s)
	switch last {
	case '。', '？', '！':
		return n, true
	default:
		return 0, false
	}
}

func loadLinks(path string, jpnByID map[int]int32) ([][]int, map[int]struct{}, error) {
	rc, err := openCompressedTSV(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer rc.Close()

	jpnToTargets := make([][]int, len(jpnByID))
	needed := make(map[int]struct{}, len(jpnByID))

	err = scanLines(rc, func(line string) error {
		fromStr, toStr, ok := strings.Cut(line, "\t")
		if !ok {
			return nil
		}
		fromID, err1 := strconv.Atoi(fromStr)
		if err1 != nil {
			return nil
		}
		idx, ok := jpnByID[fromID]
		if !ok {
			return nil
		}
		toID, err2 := strconv.Atoi(strings.TrimSpace(toStr))
		if err2 != nil {
			return nil
		}
		jpnToTargets[idx] = append(jpnToTargets[idx], toID)
		needed[toID] = struct{}{}
		return nil
	})
	return jpnToTargets, needed, err
}

func loadTranslations(path string, needed map[int]struct{}) (map[int]string, error) {
	rc, err := openCompressedTSV(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer rc.Close()

	out := make(map[int]string, len(needed)/2)
	err = scanLines(rc, func(line string) error {
		idStr, rest, ok := strings.Cut(line, "\t")
		if !ok {
			return nil
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return nil
		}
		if _, want := needed[id]; !want {
			return nil
		}
		_, text, ok := strings.Cut(rest, "\t")
		if !ok {
			return nil
		}
		text = strings.TrimSpace(text)
		if text != "" && utf8.RuneCountInString(text) <= 140 {
			out[id] = text
		}
		return nil
	})
	return out, err
}

func pickBestTranslation(targets []int, cmnTexts, engTexts map[int]string, lang string) string {
	if lang == "zh-TW" && len(cmnTexts) > 0 {
		for _, id := range targets {
			if txt := cmnTexts[id]; txt != "" {
				return toTraditionalZH(txt)
			}
		}
	}
	for _, id := range targets {
		if txt := engTexts[id]; txt != "" {
			return txt
		}
	}
	return ""
}

func (m *tatoebaMatcher) indexAll(t *tokenizer.Tokenizer) {
	particles := targetParticlesSet()
	type tokInfo struct {
		surface string
		isPart  bool
	}

	for idx := range m.sentences {
		s := &m.sentences[idx]
		rawTokens := t.Analyze(s.jp, tokenizer.Normal)
		parsed := make([]tokInfo, 0, len(rawTokens))
		seenTerm := make(map[string]struct{}, 16)
		addTerm := func(term string) {
			if term == "" || term == "*" {
				return
			}
			if _, ok := seenTerm[term]; ok {
				return
			}
			seenTerm[term] = struct{}{}
			m.termIndex[term] = append(m.termIndex[term], int32(idx))
		}

		for _, tkn := range rawTokens {
			if tkn.Class == tokenizer.DUMMY {
				continue
			}
			pos := tkn.POS()
			isPart := len(pos) > 0 && pos[0] == "助詞"
			parsed = append(parsed, tokInfo{surface: tkn.Surface, isPart: isPart})

			if utf8.RuneCountInString(tkn.Surface) >= 2 || hasKanjiRune(tkn.Surface) {
				addTerm(tkn.Surface)
			}
			if base, ok := tkn.BaseForm(); ok && (utf8.RuneCountInString(base) >= 2 || hasKanjiRune(base)) {
				addTerm(base)
			}
		}

		for i, tk := range parsed {
			if !tk.isPart {
				continue
			}
			if _, ok := particles[tk.surface]; !ok {
				continue
			}
			if i == 0 || parsed[i-1].isPart {
				continue
			}
			if i+1 < len(parsed) && parsed[i+1].isPart {
				continue
			}
			s.hasParticle = true
			break
		}
	}
}

func hasKanjiRune(s string) bool {
	for _, r := range s {
		if (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) || r == '々' {
			return true
		}
	}
	return false
}

func (m *tatoebaMatcher) assignExamples(words []domain.Word) int {
	matched := 0
	for i := range words {
		w := &words[i]
		idx := m.pickForWord(*w)
		if idx < 0 {
			continue
		}
		m.used[idx] = true
		w.ExampleJP = m.sentences[idx].jp
		w.ExampleEN = m.sentences[idx].tr
		matched++
	}
	return matched
}

func (m *tatoebaMatcher) pickForWord(w domain.Word) int32 {
	const maxCandidates = 400
	const idealCutoff = 1280

	bestIdx := int32(-1)
	bestScore := -10000
	checked := make(map[int32]struct{}, 32)
	inspected := 0

	consider := func(list []int32) bool {
		for _, idx := range list {
			if _, ok := checked[idx]; ok {
				continue
			}
			checked[idx] = struct{}{}
			inspected++

			sc := m.scoreSentence(idx, w)
			if sc > bestScore || (sc == bestScore && bestIdx >= 0 && m.sentences[idx].id < m.sentences[bestIdx].id) {
				bestScore = sc
				bestIdx = idx
			}
			if bestScore >= idealCutoff || inspected >= maxCandidates {
				return true
			}
		}
		return false
	}

	if consider(m.termIndex[w.Kanji]) {
		return bestIdx
	}
	if w.Kana != w.Kanji && consider(m.termIndex[w.Kana]) {
		return bestIdx
	}
	for _, alt := range w.Alts {
		if consider(m.termIndex[alt]) {
			return bestIdx
		}
	}
	return bestIdx
}

func (m *tatoebaMatcher) scoreSentence(idx int32, w domain.Word) int {
	s := m.sentences[idx]
	score := 0
	if !m.used[idx] {
		score += 1000
	}

	hasDirectKanji := utf8.RuneCountInString(w.Kanji) >= 2 && strings.Count(s.jp, w.Kanji) == 1
	hasDirectKana := utf8.RuneCountInString(w.Kana) >= 2 && strings.Count(s.jp, w.Kana) == 1
	switch {
	case hasDirectKanji:
		score += 200
	case hasDirectKana:
		score += 150
	case strings.Contains(s.jp, w.Kanji) || (w.Kana != "" && strings.Contains(s.jp, w.Kana)):
		score += 40
	}

	if s.hasParticle {
		score += 50
	}
	if s.runes >= 10 && s.runes <= 26 {
		score += 30
	} else if s.runes > 32 {
		score -= 20
	}
	return score
}

func openCompressedTSV(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	buf := bufio.NewReaderSize(f, 256*1024)
	lower := strings.ToLower(path)

	if strings.HasSuffix(lower, ".tar.bz2") {
		bz := bzip2.NewReader(buf)
		tr := tar.NewReader(bz)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				_ = f.Close()
				return nil, fmt.Errorf("no file inside tar archive %s", path)
			}
			if err != nil {
				_ = f.Close()
				return nil, err
			}
			if hdr.Typeflag == tar.TypeReg {
				return &combinedReadCloser{Reader: tr, closers: []io.Closer{f}}, nil
			}
		}
	}
	if strings.HasSuffix(lower, ".bz2") {
		return &combinedReadCloser{Reader: bzip2.NewReader(buf), closers: []io.Closer{f}}, nil
	}
	return &combinedReadCloser{Reader: buf, closers: []io.Closer{f}}, nil
}

type combinedReadCloser struct {
	io.Reader
	closers []io.Closer
}

func (c *combinedReadCloser) Close() error {
	var firstErr error
	for _, cl := range slices.Backward(c.closers) {
		if err := cl.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func scanLines(r io.Reader, fn func(string) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if err := fn(sc.Text()); err != nil {
			return err
		}
	}
	return sc.Err()
}
