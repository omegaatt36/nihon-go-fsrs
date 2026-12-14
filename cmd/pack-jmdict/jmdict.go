package main

import (
	"bufio"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type jmKanji struct {
	Text string   `xml:"keb"`
	Inf  []string `xml:"ke_inf"`
	Pri  []string `xml:"ke_pri"`
}

type jmReading struct {
	Text    string    `xml:"reb"`
	NoKanji *struct{} `xml:"re_nokanji"`
	Restr   []string  `xml:"re_restr"`
	Inf     []string  `xml:"re_inf"`
	Pri     []string  `xml:"re_pri"`
}

type jmSense struct {
	POS   []string `xml:"pos"`
	Misc  []string `xml:"misc"`
	Gloss []string `xml:"gloss"`
}

type jmEntry struct {
	Seq      int         `xml:"ent_seq"`
	Kanjis   []jmKanji   `xml:"k_ele"`
	Readings []jmReading `xml:"r_ele"`
	Senses   []jmSense   `xml:"sense"`
}

type pairKey struct {
	kanji   string
	reading string
}

type jmIndex struct {
	entries   []*jmEntry
	byPair    map[pairKey][]*jmEntry
	byKanji   map[string][]*jmEntry
	byReading map[string][]*jmEntry
}

var entityDeclRE = regexp.MustCompile(`<!ENTITY\s+([^\s>]+)\s+["']`)

var standardXMLEntities = map[string]bool{
	"amp":  true,
	"lt":   true,
	"gt":   true,
	"quot": true,
	"apos": true,
}

func loadJMdict(path string) (*jmIndex, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open jmdict %s: %w", path, err)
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
	return parseJMdict(r)
}

func parseJMdict(r io.Reader) (*jmIndex, error) {
	dec := xml.NewDecoder(r)
	dec.Entity = make(map[string]string, 256)

	idx := &jmIndex{
		byPair:    make(map[pairKey][]*jmEntry),
		byKanji:   make(map[string][]*jmEntry),
		byReading: make(map[string][]*jmEntry),
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return idx, nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode jmdict XML: %w", err)
		}

		switch t := tok.(type) {
		case xml.Directive:
			registerDTDEntities(dec.Entity, string(t))
		case xml.StartElement:
			if t.Name.Local != "entry" {
				continue
			}
			var entry jmEntry
			if err := dec.DecodeElement(&entry, &t); err != nil {
				return nil, fmt.Errorf("decode entry: %w", err)
			}
			propagateSensePOS(&entry)
			idx.add(&entry)
		}
	}
}

// registerDTDEntities maps JMdict DTD entities (such as <!ENTITY v5k "...">)
// to their tag names so decoded <pos>/<misc>/<ke_inf> values contain the
// compact canonical JMdict codes ("v5k", "uk", "oK").
func registerDTDEntities(entities map[string]string, directive string) {
	for _, m := range entityDeclRE.FindAllStringSubmatch(directive, -1) {
		name := m[1]
		if !standardXMLEntities[name] {
			entities[name] = name
		}
	}
}

// propagateSensePOS carries prior-sense POS tags forward when omitted, as specified
// by JMdict's DTD.
func propagateSensePOS(entry *jmEntry) {
	var lastPOS []string
	for i := range entry.Senses {
		if len(entry.Senses[i].POS) > 0 {
			lastPOS = entry.Senses[i].POS
			continue
		}
		entry.Senses[i].POS = lastPOS
	}
}

func (idx *jmIndex) add(entry *jmEntry) {
	idx.entries = append(idx.entries, entry)
	for _, k := range entry.Kanjis {
		idx.byKanji[k.Text] = append(idx.byKanji[k.Text], entry)
	}
	for _, r := range entry.Readings {
		idx.byReading[r.Text] = append(idx.byReading[r.Text], entry)
		if r.NoKanji != nil {
			continue
		}
		for _, k := range entry.Kanjis {
			if len(r.Restr) > 0 && !slices.Contains(r.Restr, k.Text) {
				continue
			}
			key := pairKey{kanji: k.Text, reading: r.Text}
			idx.byPair[key] = append(idx.byPair[key], entry)
		}
	}
}

func (idx *jmIndex) match(expr, reading string) (entry *jmEntry, kanji, kana string, ok bool) {
	expr = strings.TrimSpace(expr)
	reading = strings.TrimSpace(reading)
	if expr == "" && reading == "" {
		return nil, "", "", false
	}

	readings := splitReadingVariants(reading)
	if len(readings) == 0 && expr != "" {
		readings = []string{expr}
	}

	if expr != "" && expr != reading {
		for _, r := range readings {
			if e := pickBestEntry(idx.byPair[pairKey{kanji: expr, reading: r}], expr, r); e != nil {
				return e, expr, r, true
			}
		}
		if e := pickUniqueOrPreferred(idx.byKanji[expr], expr, ""); e != nil {
			r := readingForKanji(e, expr, readings)
			return e, expr, r, true
		}
	}

	// Kana-only CSV row (expression omitted or equals reading): prefer entries
	// without kanji or marked uk ("usually written using kana alone").
	for _, r := range readings {
		if e := pickKanaPreferredEntry(idx.byReading[r]); e != nil {
			return e, r, r, true
		}
		if e := pickUniqueOrPreferred(idx.byReading[r], "", r); e != nil {
			return e, r, r, true
		}
	}

	// Strip common deck prefixes/suffixes (〜/～) as a secondary lookup.
	cleanExpr := trimAffixTilde(expr)
	if cleanExpr != "" && cleanExpr != expr {
		for _, r := range readings {
			cleanR := trimAffixTilde(r)
			if e := pickBestEntry(idx.byPair[pairKey{kanji: cleanExpr, reading: cleanR}], cleanExpr, cleanR); e != nil {
				return e, cleanExpr, cleanR, true
			}
		}
		if e := pickUniqueOrPreferred(idx.byKanji[cleanExpr], cleanExpr, ""); e != nil {
			r := readingForKanji(e, cleanExpr, readings)
			return e, cleanExpr, r, true
		}
	}

	return nil, "", "", false
}

func splitReadingVariants(reading string) []string {
	if reading == "" {
		return nil
	}
	var out []string
	for part := range strings.FieldsFuncSeq(reading, func(r rune) bool {
		return r == '、' || r == ',' || r == '・' || r == '/' || r == '／' || r == ';'
	}) {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func trimAffixTilde(s string) string {
	return strings.Trim(strings.TrimSpace(s), "〜～- ")
}

func pickBestEntry(candidates []*jmEntry, kanji, reading string) *jmEntry {
	if len(candidates) == 0 {
		return nil
	}
	best := candidates[0]
	bestScore := scoreEntryMatch(best, kanji, reading)
	for _, c := range candidates[1:] {
		if sc := scoreEntryMatch(c, kanji, reading); sc > bestScore {
			best, bestScore = c, sc
		}
	}
	return best
}

func pickUniqueOrPreferred(candidates []*jmEntry, kanji, reading string) *jmEntry {
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	best := pickBestEntry(candidates, kanji, reading)
	if hasPriorityTag(best) {
		return best
	}
	return candidates[0]
}

func pickKanaPreferredEntry(candidates []*jmEntry) *jmEntry {
	var ukEntry *jmEntry
	for _, c := range candidates {
		if len(c.Kanjis) == 0 && !entryHasSkipInf(c) {
			return c
		}
		if ukEntry == nil && entryHasMisc(c, "uk") && !entryHasSkipInf(c) {
			ukEntry = c
		}
	}
	return ukEntry
}

func scoreEntryMatch(e *jmEntry, kanji, reading string) int {
	score := 0
	if hasPriorityTag(e) {
		score += 100
	}
	if entryHasSkipInf(e) {
		score -= 50
	}
	for _, k := range e.Kanjis {
		if k.Text == kanji {
			if len(k.Pri) > 0 {
				score += 40
			}
			if !hasSkipKanjiInf(k.Inf) {
				score += 20
			}
		}
	}
	for _, r := range e.Readings {
		if r.Text == reading {
			if len(r.Pri) > 0 {
				score += 40
			}
			if !hasSkipReadingInf(r.Inf) {
				score += 20
			}
		}
	}
	return score
}

func readingForKanji(e *jmEntry, kanji string, fallbacks []string) string {
	for _, r := range e.Readings {
		if r.NoKanji != nil || hasSkipReadingInf(r.Inf) {
			continue
		}
		if len(r.Restr) > 0 && !slices.Contains(r.Restr, kanji) {
			continue
		}
		return r.Text
	}
	for _, r := range e.Readings {
		if r.NoKanji == nil {
			return r.Text
		}
	}
	if len(fallbacks) > 0 {
		return fallbacks[0]
	}
	return ""
}

func entryHasMisc(e *jmEntry, target string) bool {
	return len(e.Senses) > 0 && slices.Contains(e.Senses[0].Misc, target)
}

func entryHasSkipInf(e *jmEntry) bool {
	if len(e.Senses) > 0 && (slices.Contains(e.Senses[0].Misc, "arch") || slices.Contains(e.Senses[0].Misc, "obsc")) {
		return true
	}
	return false
}

func hasSkipKanjiInf(inf []string) bool {
	for _, tag := range inf {
		switch tag {
		case "oK", "iK", "rK", "sK", "ateji":
			return true
		}
	}
	return false
}

func hasSkipReadingInf(inf []string) bool {
	for _, tag := range inf {
		switch tag {
		case "ok", "ik", "rk", "sk":
			return true
		}
	}
	return false
}

func hasPriorityTag(e *jmEntry) bool {
	for _, k := range e.Kanjis {
		if len(k.Pri) > 0 {
			return true
		}
	}
	for _, r := range e.Readings {
		if len(r.Pri) > 0 {
			return true
		}
	}
	return false
}

// inferLevelFromPriority assigns an approximate JLPT band from JMdict frequency
// markers (nf01..nf48, ichi1, news1, spec1) when no external JLPT list is given.
func inferLevelFromPriority(e *jmEntry) (domain.JLPTLevel, bool) {
	bestNF := 999
	common := false
	check := func(pris []string) {
		for _, p := range pris {
			switch p {
			case "ichi1", "news1", "spec1":
				common = true
			}
			if strings.HasPrefix(p, "nf") && len(p) == 4 {
				if n, err := strconv.Atoi(p[2:]); err == nil && n < bestNF {
					bestNF = n
				}
			}
		}
	}
	for _, k := range e.Kanjis {
		check(k.Pri)
	}
	for _, r := range e.Readings {
		check(r.Pri)
	}

	switch {
	case bestNF <= 4:
		return domain.LevelN5, true
	case bestNF <= 8:
		return domain.LevelN4, true
	case bestNF <= 14:
		return domain.LevelN3, true
	case bestNF <= 24:
		return domain.LevelN2, true
	case bestNF <= 48 || common:
		return domain.LevelN1, true
	default:
		return "", false
	}
}

func (idx *jmIndex) fallbackWords(lang string) []domain.Word {
	out := make([]domain.Word, 0, 8000)
	seen := make(map[string]bool, 8000)
	for _, e := range idx.entries {
		lvl, ok := inferLevelFromPriority(e)
		if !ok {
			continue
		}
		reading := pickPrimaryReading(e)
		if reading == "" {
			continue
		}
		kanji := reading
		if !entryHasMisc(e, "uk") {
			if k := pickPrimaryKanji(e); k != "" {
				kanji = k
			}
		}
		w := buildWordFromEntry(e, kanji, reading, "", lvl, lang)
		key := w.ItemKey()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, w)
	}
	return out
}

func pickPrimaryKanji(e *jmEntry) string {
	for _, k := range e.Kanjis {
		if !hasSkipKanjiInf(k.Inf) {
			return k.Text
		}
	}
	if len(e.Kanjis) > 0 {
		return e.Kanjis[0].Text
	}
	return ""
}

func pickPrimaryReading(e *jmEntry) string {
	for _, r := range e.Readings {
		if !hasSkipReadingInf(r.Inf) {
			return r.Text
		}
	}
	if len(e.Readings) > 0 {
		return e.Readings[0].Text
	}
	return ""
}

func buildWordFromEntry(e *jmEntry, kanji, kana, fallbackGloss string, level domain.JLPTLevel, lang string) domain.Word {
	if kanji == "" {
		kanji = kana
	}
	w := domain.Word{
		Kanji:   kanji,
		Kana:    kana,
		Romaji:  domain.KanaToRomaji(kana),
		Simple:  fallbackGloss,
		English: fallbackGloss,
		Level:   level,
	}
	if e == nil {
		return w
	}

	w.Alts = collectAlts(e, kanji)
	full := formatFullGloss(e)
	if full == "" {
		full = fallbackGloss
	}
	w.English = full

	posTag := mapJMdictPOS(primaryPOSCodes(e), kana, lang)
	concise := formatSimpleGloss(e, fallbackGloss)
	if posTag != "" && concise != "" {
		w.Simple = "[" + posTag + "] " + concise
	} else if posTag != "" {
		w.Simple = "[" + posTag + "]"
	} else {
		w.Simple = concise
	}
	return w
}

func collectAlts(e *jmEntry, primaryKanji string) []string {
	var alts []string
	seen := map[string]bool{primaryKanji: true}
	for _, k := range e.Kanjis {
		if seen[k.Text] || hasSkipKanjiInf(k.Inf) {
			continue
		}
		seen[k.Text] = true
		alts = append(alts, k.Text)
		if len(alts) >= 4 {
			break
		}
	}
	return alts
}

func primaryPOSCodes(e *jmEntry) []string {
	if len(e.Senses) == 0 {
		return nil
	}
	return e.Senses[0].POS
}

func formatSimpleGloss(e *jmEntry, fallback string) string {
	if len(e.Senses) == 0 || len(e.Senses[0].Gloss) == 0 {
		return fallback
	}
	var chosen []string
	totalRunes := 0
	for _, g := range e.Senses[0].Gloss {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		r := utf8.RuneCountInString(g)
		if len(chosen) > 0 && totalRunes+2+r > 68 {
			break
		}
		chosen = append(chosen, g)
		totalRunes += r + 2
		if len(chosen) >= 3 {
			break
		}
	}
	if len(chosen) == 0 {
		return fallback
	}
	return strings.Join(chosen, "; ")
}

func formatFullGloss(e *jmEntry) string {
	var parts []string
	seen := make(map[string]bool)
	for i, s := range e.Senses {
		if i >= 4 {
			break
		}
		for _, g := range s.Gloss {
			g = strings.TrimSpace(g)
			if g == "" || seen[g] {
				continue
			}
			seen[g] = true
			parts = append(parts, g)
		}
	}
	return strings.Join(parts, "; ")
}

func mapJMdictPOS(codes []string, kana, lang string) string {
	if len(codes) == 0 {
		return ""
	}
	has := func(c string) bool { return slices.Contains(codes, c) }
	hasPrefix := func(p string) bool {
		for _, c := range codes {
			if strings.HasPrefix(c, p) {
				return true
			}
		}
		return false
	}

	isVI := has("vi")
	isVT := has("vt")
	isSuruEnding := strings.HasSuffix(kana, "する")

	var tags []string
	add := func(t string) {
		if t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}

	if lang == "zh-TW" {
		if hasPrefix("v5") {
			switch {
			case isVT && !isVI:
				add("他動1")
			case isVI && !isVT:
				add("自動1")
			default:
				add("動1")
			}
		}
		if has("v1") || has("v1-s") || has("vz") {
			switch {
			case isVT && !isVI:
				add("他動2")
			case isVI && !isVT:
				add("自動2")
			default:
				add("動2")
			}
		}
		if has("vk") || (isSuruEnding && (has("vs-i") || has("vs-s"))) {
			switch {
			case isVT && !isVI:
				add("他動3")
			case isVI && !isVT:
				add("自動3")
			default:
				add("動3")
			}
		}
		if has("adj-i") || has("adj-ix") {
			add("イ形")
		}
		if has("adj-na") {
			add("ナ形")
		}
		if (has("vs") || has("vs-i") || has("vs-s")) && !isSuruEnding {
			add("名")
			if isVT && !isVI {
				add("他動3")
			} else if isVI && !isVT {
				add("自動3")
			} else {
				add("他動3")
			}
		} else if has("n") || has("n-adv") || has("n-t") || has("adj-no") {
			add("名")
		}
		if has("pn") {
			add("代")
		}
		if has("adv") || has("adv-to") {
			add("副")
		}
		if has("prt") {
			add("助")
		}
		if has("conj") {
			add("接")
		}
		if has("int") {
			add("感")
		}
		if has("ctr") {
			add("量")
		}
		if has("exp") {
			add("連語")
		}
		if has("pref") {
			add("接頭")
		}
		if has("suf") {
			add("接尾")
		}
		return strings.Join(tags, "・")
	}

	// Default: English compact tokens matching domain.IsVerb / domain.ClassifyAdjective.
	if hasPrefix("v5") {
		add("v5")
	}
	if has("v1") || has("v1-s") || has("vz") {
		add("v1")
	}
	if has("vk") {
		add("vk")
	}
	if isSuruEnding && (has("vs-i") || has("vs-s")) {
		add("vs-i")
	}
	if hasPrefix("v5") || has("v1") || has("v1-s") || has("vz") || has("vk") || (isSuruEnding && (has("vs-i") || has("vs-s"))) {
		if isVT {
			add("vt")
		}
		if isVI {
			add("vi")
		}
	}
	if has("adj-i") || has("adj-ix") {
		add("i-adj")
	}
	if has("adj-na") {
		add("na-adj")
	}
	if (has("vs") || has("vs-i") || has("vs-s")) && !isSuruEnding {
		add("n")
		add("suru")
	} else if has("n") || has("n-adv") || has("n-t") || has("adj-no") {
		add("n")
	}
	if has("pn") {
		add("pron")
	}
	if has("adv") || has("adv-to") {
		add("adv")
	}
	if has("prt") {
		add("prt")
	}
	if has("conj") {
		add("conj")
	}
	if has("int") {
		add("int")
	}
	if has("ctr") {
		add("ctr")
	}
	if has("exp") {
		add("exp")
	}
	if has("pref") {
		add("pref")
	}
	if has("suf") {
		add("suf")
	}
	return strings.Join(tags, "・")
}
