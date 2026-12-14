package main

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	opencc "github.com/longbridgeapp/opencc"
	_ "modernc.org/sqlite"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type word struct {
	Kanji     string
	Kana      string
	Romaji    string
	Simple    string
	English   string
	ExampleJP string
	ExampleEN string
	Audio     string
	Level     string
	// Alts holds equally-acceptable alternate spellings of Kanji, extracted
	// from Anki markup by splitKanjiVariants. Does not include Kanji itself.
	Alts []string
	// Pitch holds the accent numbers of Kana parsed from the 声调 field.
	Pitch []int
}

var (
	audioBitrate = flag.String("audio-bitrate", "32k", "ffmpeg bitrate (e.g. 32k) to transcode clips to before dedup/storage; empty keeps the source bytes")
	dataDir      = flag.String("data-dir", filepath.Join("tmp", "data-pack"), "output directory receiving words.json")
	audioDir     = flag.String("audio-dir", filepath.Join("tmp", "audio"), "output directory receiving mp3 clips and audio-index.json")
)

// audioIndex interns media blobs in memory, content-addressed by md5, and defers
// every write to flush. Writing during parsing would orphan notes dedup later drops.
type audioIndex struct {
	blobs  map[string][]byte
	outDir string
	// cached maps the pre-transcode source md5 to the stored file name, persisted
	// in audio-index.json. A re-run cannot recompute the transcoded digest without ffmpeg.
	cached map[string]string
}

const audioManifestName = "audio-index.json"

func newAudioIndex(outDir string) *audioIndex {
	ai := &audioIndex{blobs: map[string][]byte{}, outDir: outDir}
	raw, err := os.ReadFile(filepath.Join(outDir, audioManifestName))
	if err == nil {
		_ = json.Unmarshal(raw, &ai.cached)
	}
	if ai.cached == nil {
		ai.cached = map[string]string{}
	}
	return ai
}

func (a *audioIndex) intern(blob []byte) string {
	srcSum := md5.Sum(blob)
	srcKey := hex.EncodeToString(srcSum[:])
	if name, ok := a.cached[srcKey]; ok {
		if _, err := os.Stat(filepath.Join(a.outDir, name)); err == nil {
			return name
		}
		delete(a.cached, srcKey)
	}
	if *audioBitrate != "" {
		if out, err := transcodeAudio(blob, *audioBitrate); err == nil && len(out) > 0 {
			blob = out
		}
		// Transcode failure falls back to the source bytes. A degraded clip
		// beats a silent listening question.
	}
	sum := md5.Sum(blob)
	digest := hex.EncodeToString(sum[:])
	if _, ok := a.blobs[digest]; !ok {
		a.blobs[digest] = blob
	}
	name := digest + ".mp3"
	a.cached[srcKey] = name
	return name
}

// transcodeAudio re-encodes an mp3 blob through ffmpeg at the given average
// bitrate, mono, 24 kHz. Callers fall back to the source bytes when it fails.
func transcodeAudio(blob []byte, bitrate string) ([]byte, error) {
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-i", "pipe:0",
		"-codec:a", "libmp3lame", "-b:a", bitrate, "-ac", "1", "-ar", "24000",
		"-f", "mp3", "pipe:1",
	)
	cmd.Stdin = bytes.NewReader(blob)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// flush writes exactly the referenced clips and deletes every other .mp3 in
// outDir, so stale clips from removed or deduped notes do not accumulate.
func (a *audioIndex) flush(referenced map[string]struct{}) (int, error) {
	if err := os.MkdirAll(a.outDir, 0o755); err != nil {
		return 0, err
	}

	written := 0
	for name := range referenced {
		digest := strings.TrimSuffix(name, ".mp3")
		blob, ok := a.blobs[digest]
		if !ok {
			// Referenced but not captured this run, or reused via the manifest
			// from a previous run. Either way the file is already on disk.
			continue
		}
		if err := os.WriteFile(filepath.Join(a.outDir, name), blob, 0o644); err != nil {
			return written, err
		}
		written++
	}

	entries, err := os.ReadDir(a.outDir)
	if err != nil {
		return written, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mp3") {
			continue
		}
		if _, ok := referenced[e.Name()]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(a.outDir, e.Name())); err != nil {
			return written, err
		}
	}

	if raw, err := json.Marshal(a.cached); err == nil {
		if err := os.WriteFile(filepath.Join(a.outDir, audioManifestName), raw, 0o644); err != nil {
			return written, err
		}
	}
	return written, nil
}

var (
	soundRE = regexp.MustCompile(`\[sound:([^\]]+)\]`)
	tagRE   = regexp.MustCompile(`<[^>]+>`)
	// All three tilde characters that can open a bound-suffix headword. The
	// decks write U+301C WAVE DASH ("〜さん"), which this set once missed.
	tildeSet = map[rune]struct{}{'~': {}, '～': {}, '〜': {}}
)

type modelFields = []string

func loadModels(db *sql.DB) (map[int64]modelFields, error) {
	var modelsJSON string
	if err := db.QueryRow("select models from col").Scan(&modelsJSON); err != nil {
		return nil, fmt.Errorf("read models: %w", err)
	}
	var raw map[string]struct {
		Name string `json:"name"`
		Flds []struct {
			Name string `json:"name"`
		} `json:"flds"`
	}
	if err := json.Unmarshal([]byte(modelsJSON), &raw); err != nil {
		return nil, fmt.Errorf("parse models json: %w", err)
	}
	out := map[int64]modelFields{}
	for midStr, mod := range raw {
		var mid int64
		if _, err := fmt.Sscanf(midStr, "%d", &mid); err != nil {
			return nil, fmt.Errorf("parse model id %q: %w", midStr, err)
		}
		names := make([]string, 0, len(mod.Flds))
		for _, f := range mod.Flds {
			names = append(names, f.Name)
		}
		out[mid] = names
	}
	return out, nil
}

// fieldAliases normalizes common Anki JLPT deck schemas onto one record shape.
// 発音 and 发音 both alias to "audio_p" so pronunciation clips map consistently.
var fieldAliases = map[string]string{
	// English-glossed schema
	"Audio":                                "audio",
	"Vocab Audio":                          "audio",
	"Target Japanese Word":                 "word",
	"Target Word Furigana":                 "furigana",
	"Target Japanese Word 2":               "word2",
	"Target Furigana 2":                    "furigana2",
	"Target Romaji":                        "romaji",
	"Simple Definition":                    "simple",
	"English Definition (Lengthy Version)": "english",
	"Japanese Example Sentence":            "exjp",
	"English Translation of Sentence":      "exen",
	"Notes":                                "notes",
	// Chinese-glossed schema with pitch and kana fields
	"Expression":    "word",
	"假名":            "kana_rb",
	"声调":            "pitch",
	"中文释义":          "simple",
	"日文释义":          "english",
	"例句":            "exjp_rb",
	"例句翻译":          "exen",
	"発音":            "audio_p",
	"发音":            "audio_p",
	"Pronunciation": "audio",
}

func parseNote(flds string, names []string) map[string]string {
	parts := strings.Split(flds, "\x1f")
	out := map[string]string{}
	for i, name := range names {
		if i >= len(parts) {
			break
		}
		alias := fieldAliases[name]
		if alias == "" {
			alias = name
		}
		out[alias] = parts[i]
	}
	return out
}

func audioFilename(audioField string) string {
	m := soundRE.FindStringSubmatch(audioField)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

func stripTilde(s string) string {
	for {
		r := []rune(s)
		if len(r) == 0 {
			return s
		}
		if _, ok := tildeSet[r[0]]; ok {
			s = string(r[1:])
			continue
		}
		break
	}
	for {
		r := []rune(s)
		if len(r) == 0 {
			return s
		}
		if _, ok := tildeSet[r[len(r)-1]]; ok {
			s = string(r[:len(r)-1])
			continue
		}
		return s
	}
}

func stripTags(s string) string {
	s = tagRE.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(s)
}

// normalizeExample strips the deck's "▲" header and trims. Half-width spaces
// stay: they are the only ruby-group boundaries ParseRuby can recover.
func normalizeExample(s string) string {
	s = strings.TrimPrefix(s, "▲")
	return strings.TrimSpace(s)
}

// stripTagsInline removes HTML markup without separators, unlike stripTags.
// An inserted space would split a ruby pair like "漢<sub>かん</sub>字" apart.
func stripTagsInline(s string) string {
	s = tagRE.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.TrimSpace(s)
}

func readAPKG(path, level string, ai *audioIndex) ([]word, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open apkg %s: %w", path, err)
	}
	defer zr.Close()

	mediaMap := map[string]string{}
	if f, err := zr.Open("media"); err == nil {
		raw, _ := io.ReadAll(f)
		f.Close()
		_ = json.Unmarshal(raw, &mediaMap)
	}

	dbName := ""
	for _, f := range zr.File {
		if f.Name == "collection.anki21" || f.Name == "collection.anki2" {
			dbName = f.Name
			break
		}
	}
	if dbName == "" {
		return nil, fmt.Errorf("apkg %s: no collection db", path)
	}
	dbFile, err := zr.Open(dbName)
	if err != nil {
		return nil, fmt.Errorf("open %s in %s: %w", dbName, path, err)
	}
	dbBytes, err := io.ReadAll(dbFile)
	dbFile.Close()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dbName, err)
	}

	tmp, err := os.CreateTemp("", "anki-*.anki2")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(dbBytes); err != nil {
		tmp.Close()
		return nil, err
	}
	tmp.Close()

	db, err := sql.Open("sqlite", tmpName)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	models, err := loadModels(db)
	if err != nil {
		return nil, err
	}

	rows, err := db.Query("select id, mid, flds from notes order by id")
	if err != nil {
		return nil, fmt.Errorf("query notes: %w", err)
	}
	defer rows.Close()

	nameToZip := map[string]string{}
	for k, v := range mediaMap {
		nameToZip[v] = k
	}

	// Dedup by (Kanji, Kana, Romaji, Level), keeping the first occurrence.
	// Upstream decks contain a handful of fully identical notes.
	seenKeys := map[string]struct{}{}

	var words []word
	for rows.Next() {
		var nid int64
		var mid int64
		var flds string
		if err := rows.Scan(&nid, &mid, &flds); err != nil {
			return nil, err
		}
		names, ok := models[mid]
		if !ok {
			continue
		}
		rec := parseNote(flds, names)

		// 假名 presence marks a Chinese-glossed deck note; English-glossed notes leave it empty.
		if rec["kana_rb"] != "" {
			w, ok := parseKanaFieldNote(rec, level, nameToZip, zr, ai)
			if !ok {
				continue
			}
			dedupKey := strings.Join([]string{w.Kanji, w.Kana, w.Romaji, w.Level}, "\x1f")
			if _, dup := seenKeys[dedupKey]; dup {
				continue
			}
			seenKeys[dedupKey] = struct{}{}
			words = append(words, w)
			continue
		}

		kanji := stripTagsInline(rec["word"])
		kana := stripTilde(strings.TrimSpace(firstNonEmpty(rec["furigana2"], rec["furigana"])))
		romaji := stripTilde(strings.TrimSpace(rec["romaji"]))
		if kanji == "" || kana == "" || romaji == "" {
			continue
		}
		dedupKey := strings.Join([]string{kanji, kana, romaji, level}, "\x1f")
		if _, dup := seenKeys[dedupKey]; dup {
			continue
		}
		seenKeys[dedupKey] = struct{}{}

		audioFile := ""
		if mname := audioFilename(rec["audio"]); mname != "" {
			if zipKey, ok := nameToZip[mname]; ok {
				if ef, err := zr.Open(zipKey); err == nil {
					blob, _ := io.ReadAll(ef)
					ef.Close()
					if len(blob) > 0 {
						audioFile = ai.intern(blob)
					}
				}
			}
		}

		words = append(words, word{
			Kanji:     kanji,
			Kana:      kana,
			Romaji:    romaji,
			Simple:    strings.TrimSpace(rec["simple"]),
			English:   stripTags(rec["english"]),
			ExampleJP: normalizeExample(stripTagsInline(rec["exjp"])),
			ExampleEN: stripTags(rec["exen"]),
			Audio:     audioFile,
			Level:     level,
		})
	}
	return words, rows.Err()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// isASCII tells a loanword headword ("ice cream", "escalator") apart from
// a Japanese spelling. Such entries have no kanji spelling of their own.
func isASCII(s string) bool {
	for _, r := range s {
		if r > 0x7f {
			return false
		}
	}
	return s != ""
}

// parseKanaFieldNote converts one Chinese-glossed schema note into a word. ok
// is false for empty placeholder notes and unsalvageable malformed ones.
func parseKanaFieldNote(rec map[string]string, level string, nameToZip map[string]string, zr *zip.ReadCloser, ai *audioIndex) (word, bool) {
	kana := stripTilde(strings.TrimSpace(stripTagsInline(rec["kana_rb"])))
	rawWord := stripTilde(strings.TrimSpace(strings.ReplaceAll(stripTagsInline(rec["word"]), "\u00a0", "")))
	// Normalize full-width optional-suffix parens （） onto the ASCII form
	// splitKanjiVariants parses.
	rawWord = strings.NewReplacer("（", "(", "）", ")").Replace(rawWord)
	gloss := toTraditional(strings.TrimSpace(strings.ReplaceAll(stripTagsInline(rec["simple"]), "\u00a0", "")))

	// Malformed notes carry 声调 pitch markers ("①", "[0]") in 假名 or swap the
	// two spelling fields (word へや / kana 部屋). Repair, salvage, or drop.
	switch {
	case isAllKanaBody(kana):
	case containsKanjiStr(kana) && isAllKanaBody(rawWord):
		kana, rawWord = rawWord, kana
	case isAllKanaBody(rawWord) && gloss != "":
		kana = rawWord
	default:
		return word{}, false
	}
	if rawWord == "" || kana == "" {
		return word{}, false
	}

	kanji := rawWord
	if fixed, ok := deckWordCorrections[kanji]; ok {
		kanji = fixed
		rawWord = fixed
	}
	if isASCII(kanji) || !containsJapaneseScript(kanji) {
		// Loanwords whose headword is the English source word have no Japanese
		// spelling. The katakana reading doubles as the headword.
		kanji = kana
	}

	exJP, exZH := splitMarkedExample(rec["exjp_rb"])
	if exZH == "" {
		exZH = stripTags(rec["exen"])
	}
	exZH = toTraditional(exZH)

	audioFile := ""
	mname := audioFilename(firstNonEmpty(rec["audio_p"], rec["audio"]))
	if mname != "" {
		if zipKey, ok := nameToZip[mname]; ok {
			if ef, err := zr.Open(zipKey); err == nil {
				blob, _ := io.ReadAll(ef)
				ef.Close()
				if len(blob) > 0 {
					audioFile = ai.intern(blob)
				}
			}
		}
	}

	return word{
		Kanji:     kanji,
		Kana:      correctDeckKana(rawWord, kana),
		Romaji:    kanaToRomaji(kana),
		Simple:    gloss,
		ExampleJP: exJP,
		ExampleEN: strings.TrimSpace(exZH),
		Audio:     audioFile,
		Level:     level,
		Pitch:     parsePitch(stripTagsInline(rec["pitch"])),
	}, true
}

// parsePitch reads a 声调 field: "[0]" is flat and a circled digit ①..⑳ is the
// mora after which the pitch falls, so "[0]③" lists two accents. Repeats and
// anything else (the placeholder notes' empty or <br> values) are dropped.
func parsePitch(s string) []int {
	var out []int
	add := func(n int) {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	for rest := s; rest != ""; {
		if after, ok := strings.CutPrefix(rest, "[0]"); ok {
			add(0)
			rest = after
			continue
		}
		r, size := utf8.DecodeRuneInString(rest)
		if r >= '①' && r <= '⑳' {
			add(int(r-'①') + 1)
		}
		rest = rest[size:]
	}
	return out
}

// isAllKanaBody reports whether s is a plausible kana reading. Pitch markers
// like "①" or "[0]" in the 假名 field fail this malformed-note gate.
func isAllKanaBody(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'ぁ' && r <= 'ゖ',
			r >= 'ァ' && r <= 'ヺ',
			r == 'ー', r == '・', r == 'ゝ', r == 'ゞ':
		default:
			return false
		}
	}
	return true
}

func containsKanjiStr(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han) {
			return true
		}
	}
	return false
}

func containsJapaneseScript(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) {
			return true
		}
	}
	return false
}

// deckKanaCorrections fixes readings decks get outright wrong, keyed on
// (Expression, 假名).
var deckKanaCorrections = map[string]string{
	"どうのこうの\tどうのこう": "どうのこうの", // deck truncated the final の
}

var deckWordCorrections = map[string]string{
	"—緒":  "一緒",  // deck wrote U+2014 em dash for 一
	"—緒に": "一緒に", // ditto
}

func correctDeckKana(word, kana string) string {
	if fixed, ok := deckKanaCorrections[word+"\t"+kana]; ok {
		return fixed
	}
	return kana
}

// splitMarkedExample extracts the (Japanese, Chinese) pair from a raw 例句 field.
// Tags strip inline, pairs split on △ markers, at the first "/".
func splitMarkedExample(raw string) (jp, zh string) {
	s := stripTagsInline(raw)
	s = strings.ReplaceAll(s, "\u00a0", "")
	// Sentences using this schema carry no ruby markup, so half-width spaces are
	// not ruby-group boundaries.
	s = strings.ReplaceAll(s, " ", "")
	pairs := strings.Split(s, "△")
	for _, p := range pairs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if idx := strings.IndexByte(p, '/'); idx >= 0 {
			return strings.TrimSpace(p[:idx]), strings.TrimSpace(p[idx+1:])
		}
		return p, ""
	}
	return "", ""
}

// kanaToRomaji builds Hepburn romaji from the domain kana tables when a deck
// carries no romanization. Unmatched runes pass through unchanged.
func kanaToRomaji(kana string) string {
	hira := map[string]string{}
	kata := map[string]string{}
	for _, k := range domain.All {
		hira[k.Hiragana] = k.Romaji
		kata[k.Katakana] = k.Romaji
	}
	lookup := func(runes []rune) (string, int, bool) {
		if len(runes) >= 2 {
			seq := string(runes[:2])
			if r, ok := hira[seq]; ok {
				return r, 2, true
			}
			if r, ok := kata[seq]; ok {
				return r, 2, true
			}
		}
		seq := string(runes[0])
		if r, ok := hira[seq]; ok {
			return r, 1, true
		}
		if r, ok := kata[seq]; ok {
			return r, 1, true
		}
		return "", 0, false
	}

	runes := []rune(kana)
	var out []byte
	lastVowel := byte(' ')
	for i := 0; i < len(runes); {
		switch runes[i] {
		case 'っ', 'ッ':
			if i+1 < len(runes) {
				r, _, ok := lookup(runes[i+1:])
				if ok && r != "" {
					out = append(out, r[0])
				}
			}
			i++
			continue
		case 'ー':
			out = append(out, lastVowel)
			i++
			continue
		}
		r, n, ok := lookup(runes[i:])
		if !ok {
			// Small foreign-sound kana the tables do not model (ァィゥェォ, ヴ)
			// degrade to a vowel or a best-effort romaji.
			switch runes[i] {
			case 'ァ':
				r, n = "a", 1
			case 'ィ':
				r, n = "i", 1
			case 'ゥ':
				r, n = "u", 1
			case 'ェ':
				r, n = "e", 1
			case 'ォ':
				r, n = "o", 1
			case 'ヴ':
				r, n = "vu", 1
			default:
				out = append(out, string(runes[i])...)
				i++
				continue
			}
		}
		out = append(out, r...)
		lastVowel = r[len(r)-1]
		i += n
	}
	return string(out)
}

// zhConverter lazily builds the s2twp converter. The decks gloss in simplified
// Chinese, and the generated table serves Traditional-Chinese readers.
var zhConverter *opencc.OpenCC

// glossErrW is a var so tests can capture conversion-failure output.
var glossErrW io.Writer = os.Stderr

func toTraditional(s string) string {
	if s == "" {
		return s
	}
	if zhConverter == nil {
		c, err := opencc.New("s2twp")
		if err != nil {
			fmt.Fprintf(glossErrW, "s2twp init failed: %v\n", err)
			// No dictionaries available. Keep the source text rather than fail
			// the import over a display preference.
			return s
		}
		zhConverter = c
	}
	out, err := zhConverter.Convert(s)
	if err != nil {
		fmt.Fprintf(glossErrW, "s2twp conversion failed for %q: %v\n", s, err)
		return s
	}
	return out
}

func detectLevel(path string) string {
	up := strings.ToUpper(filepath.Base(path))
	for _, lvl := range []string{"N5", "N4", "N3", "N2", "N1"} {
		if strings.Contains(up, lvl) {
			return lvl
		}
	}
	return "N5"
}

var jlptLevelRank = map[string]int{"N5": 0, "N4": 1, "N3": 2, "N2": 3, "N1": 4}

// dedupCrossDeck folds duplicate (Kanji, Kana) entries across decks into the
// copy with the lowest JLPT level (for example when N4 also repeats N5 entries).
func dedupCrossDeck(words []word) []word {
	type key struct{ Kanji, Kana string }

	order := make([]key, 0, len(words))
	groups := make(map[key][]word, len(words))
	for _, w := range words {
		k := key{w.Kanji, w.Kana}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], w)
	}

	out := make([]word, 0, len(order))
	for _, k := range order {
		group := groups[k]
		if len(group) == 1 {
			out = append(out, group[0])
			continue
		}
		sort.SliceStable(group, func(i, j int) bool {
			return jlptLevelRank[group[i].Level] < jlptLevelRank[group[j].Level]
		})
		kept := group[0]
		for _, dropped := range group[1:] {
			kept = mergeDuplicate(kept, dropped)
		}
		out = append(out, kept)
	}
	return out
}

// mergeDuplicate folds a dropped cross-deck duplicate into the kept entry.
// Distinct Simple glosses concatenate, empty fields fall back, Alts union.
func mergeDuplicate(kept, dropped word) word {
	kept.Simple = mergeSimple(kept.Simple, dropped.Simple)
	if kept.English == "" {
		kept.English = dropped.English
	}
	if kept.ExampleJP == "" {
		kept.ExampleJP = dropped.ExampleJP
	}
	if kept.ExampleEN == "" {
		kept.ExampleEN = dropped.ExampleEN
	}
	if kept.Audio == "" {
		kept.Audio = dropped.Audio
	}
	if len(kept.Pitch) == 0 {
		kept.Pitch = dropped.Pitch
	}
	kept.Alts = mergeAlts(kept.Alts, dropped.Alts)
	return kept
}

// mergeSimple appends addition unless the kept list already holds it. Groups
// grow past two members once kanji-cleaned dedup keys collide again.
func mergeSimple(kept, addition string) string {
	if addition == "" || addition == kept {
		return kept
	}
	if kept == "" {
		return addition
	}

	for part := range strings.SplitSeq(kept, "; ") {
		if part == addition {
			return kept
		}
	}
	return kept + "; " + addition
}

func mergeAlts(kept, addition []string) []string {
	if len(addition) == 0 {
		return kept
	}
	seen := make(map[string]struct{}, len(kept))
	for _, a := range kept {
		seen[a] = struct{}{}
	}
	out := kept
	for _, a := range addition {
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	return out
}

// parenSuffixRE matches a trailing parenthesized optional suffix like "けれど(も)".
// A leading paren never matches: group 1 requires a non-paren rune first.
var parenSuffixRE = regexp.MustCompile(`^([^()]+)\(([^()]+)\)$`)

// splitKanjiVariants normalizes Anki headword markup ("-", "(-)", "(も)", "・", ", ")
// into a primary spelling plus alts. Nakaten also joins katakana compounds, so kana decides.
func splitKanjiVariants(raw, kana string) (primary string, alts []string) {
	switch {
	case strings.HasPrefix(raw, "(-)"):
		return strings.TrimPrefix(raw, "(-)"), nil
	case strings.HasPrefix(raw, "-"):
		return strings.TrimPrefix(raw, "-"), nil
	case strings.Contains(raw, "・"):
		parts := strings.Split(raw, "・")
		if joined := strings.Join(parts, ""); joined == kana {
			return joined, nil
		}
		return parts[0], parts[1:]
	case strings.Contains(raw, ", "):
		parts := strings.Split(raw, ", ")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts[0], parts[1:]
	default:
		if m := parenSuffixRE.FindStringSubmatch(raw); m != nil {
			return m[1], []string{m[1] + m[2]}
		}
		return raw, nil
	}
}

// kanaCorrections fixes readings the decks get outright wrong, keyed on (Kanji, Kana).
// Audited against deck Romaji. A table, not a rule, because Romaji is the noisy field.
var kanaCorrections = map[string]string{
	"歩く\tありく":   "あるく",  // archaic reading, contradicted by the deck's own Romaji "aruku"
	"皆さま\tみなさん": "みなさま", // headword is 皆さま, so the reading is みなさま
	"けれど\tけれども": "けれど",  // けれども is the Alts spelling, not this one's reading
	"やはり\tやっぱり": "やはり",  // ditto: やっぱり is the alternate, やはり the headword
}

func correctKana(kanji, kana string) string {
	if fixed, ok := kanaCorrections[kanji+"\t"+kana]; ok {
		return fixed
	}
	return kana
}

// correctLoanwordKana restores the katakana reading of a loanword whose deck entry
// transliterated it into hiragana (さらだ for サラダ). Only exact back-mappings are rewritten.
func correctLoanwordKana(kanji, kana string) string {
	if kanji == "" || kana == kanji || !isAllKatakana(kanji) {
		return kana
	}
	if katakanaToHiragana(kanji) != kana {
		return kana
	}
	return kanji
}

// isAllKatakana counts the prolonged mark and the nakaten as katakana.
// unicode.Katakana alone rejects ラーメン and コート・ハンガー.
func isAllKatakana(s string) bool {
	for _, r := range s {
		if r == 'ー' || r == '・' {
			continue
		}
		if !unicode.In(r, unicode.Katakana) {
			return false
		}
	}
	return s != ""
}

func katakanaToHiragana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 0x60
		}
		return r
	}, s)
}

// maxEnglishLen caps dictionary English glosses, some past a thousand characters.
// truncateEnglish cuts at the nearest preceding sentence boundary.
const maxEnglishLen = 200

func truncateEnglish(s string) string {
	r := []rune(s)
	if len(r) <= maxEnglishLen {
		return s
	}
	cut := string(r[:maxEnglishLen])
	idx := strings.LastIndexByte(cut, '.')
	if j := strings.LastIndex(cut, "。"); j > idx {
		idx = j
	}
	if idx >= 0 {
		cut = cut[:idx+1]
	}
	return strings.TrimRight(cut, " ") + "…"
}

func main() {
	levels := flag.String("level", "", "comma-separated JLPT levels per apkg (auto-detected if empty)")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		entries, _ := filepath.Glob("*.apkg")
		args = entries
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "no .apkg files found")
		os.Exit(1)
	}

	var levelList []string
	if *levels != "" {
		levelList = strings.Split(*levels, ",")
		for i := range levelList {
			levelList[i] = strings.TrimSpace(levelList[i])
		}
		if len(levelList) != len(args) {
			fmt.Fprintf(os.Stderr, "--level count %d must match apkg count %d\n", len(levelList), len(args))
			os.Exit(2)
		}
	} else {
		for _, p := range args {
			levelList = append(levelList, detectLevel(p))
		}
	}

	ai := newAudioIndex(*audioDir)

	var words []word
	for i, p := range args {
		before := len(words)
		lvl := levelList[i]
		ws, err := readAPKG(p, lvl, ai)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p, err)
			os.Exit(1)
		}
		words = append(words, ws...)
		fmt.Fprintf(os.Stderr, "%s: imported %d words as %s\n", filepath.Base(p), len(words)-before, lvl)
	}

	// Clean spellings before dedup. Notes like "-方" and "方・片" collide only on
	// the cleaned (Kanji, Kana) key, so a pre-cleaning pass would miss them.
	for i := range words {
		words[i].Kanji, words[i].Alts = splitKanjiVariants(words[i].Kanji, words[i].Kana)
		words[i].Kana = correctKana(words[i].Kanji, words[i].Kana)
		words[i].Kana = correctLoanwordKana(words[i].Kanji, words[i].Kana)
	}

	beforeDedup := len(words)
	words = dedupCrossDeck(words)
	fmt.Fprintf(os.Stderr, "cross-deck dedup: %d -> %d entries (%d duplicates merged)\n",
		beforeDedup, len(words), beforeDedup-len(words))

	for i := range words {
		words[i].English = truncateEnglish(words[i].English)
	}

	sort.SliceStable(words, func(i, j int) bool {
		a, b := words[i], words[j]
		if a.Level != b.Level {
			return a.Level < b.Level
		}
		if a.Kanji != b.Kanji {
			return a.Kanji < b.Kanji
		}
		if a.Kana != b.Kana {
			return a.Kana < b.Kana
		}
		return a.Romaji < b.Romaji
	})

	referenced := map[string]struct{}{}
	for _, w := range words {
		if w.Audio != "" {
			referenced[w.Audio] = struct{}{}
		}
	}
	written, err := ai.flush(referenced)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	outPath := filepath.Join(*dataDir, "words.json")
	if err := emit(outPath, words); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d entries, %d referenced audio files written to %s)\n",
		outPath, len(words), written, *audioDir)
}

func emit(path string, words []word) error {
	out := make([]domain.Word, len(words))
	for i, w := range words {
		out[i] = domain.Word{
			Kanji:     w.Kanji,
			Kana:      w.Kana,
			Romaji:    w.Romaji,
			Simple:    w.Simple,
			English:   w.English,
			ExampleJP: w.ExampleJP,
			ExampleEN: w.ExampleEN,
			Audio:     w.Audio,
			Level:     domain.JLPTLevel(w.Level),
			Alts:      w.Alts,
			Pitch:     w.Pitch,
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}
