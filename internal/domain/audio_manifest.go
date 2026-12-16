package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// AudioManifest describes an external audio pack loaded from audio-manifest.json.
type AudioManifest struct {
	SchemaVersion string                       `json:"schema_version"`
	PackID        string                       `json:"pack_id"`
	PackVersion   string                       `json:"pack_version"`
	CreatedAt     string                       `json:"created_at"`
	Compat        string                       `json:"nihon_go_fsrs_compat"`
	Profile       AudioProfile                 `json:"profile"`
	Attributions  []AudioAttribution           `json:"attributions"`
	Items         map[string]AudioManifestItem `json:"items"`
	Checksums     AudioChecksums               `json:"checksums"`

	byWordBase     map[string][]string
	byWordDemoBase map[string][]string
	byGrammarPoint map[string][]string
}

// AudioProfile records the target audio format and loudness parameters of a pack.
type AudioProfile struct {
	Format          string  `json:"format"`
	Codec           string  `json:"codec"`
	SampleRateHz    int     `json:"sample_rate_hz"`
	Channels        int     `json:"channels"`
	BitrateKbps     int     `json:"bitrate_kbps"`
	TargetLUFS      float64 `json:"target_lufs"`
	TruePeakMaxDBTP float64 `json:"true_peak_max_dbtp"`
	LeadSilenceMS   int     `json:"lead_silence_ms"`
	TrailSilenceMS  int     `json:"trail_silence_ms"`
}

// AudioAttribution describes a voice model, engine, recording, or text source in a pack.
type AudioAttribution struct {
	ID                   string `json:"id"`
	Component            string `json:"component"`
	Name                 string `json:"name"`
	License              string `json:"license"`
	LicenseURL           string `json:"license_url"`
	SourceURL            string `json:"source_url"`
	CreditText           string `json:"credit_text"`
	Redistributable      bool   `json:"redistributable"`
	CommercialOK         bool   `json:"commercial_ok"`
	AIDisclosureRequired bool   `json:"ai_disclosure_required"`
	MLTrainingProhibited bool   `json:"ml_training_prohibited"`
}

// AudioManifestItem describes one rendered audio clip and its QC telemetry.
type AudioManifestItem struct {
	Kind           string   `json:"kind"`
	Text           string   `json:"text"`
	Reading        string   `json:"reading"`
	Pitch          []int    `json:"pitch,omitempty"`
	PitchVariant   string   `json:"pitch_variant,omitempty"`
	File           string   `json:"file"`
	Rev            string   `json:"rev"`
	SHA256         string   `json:"sha256"`
	Bytes          int64    `json:"bytes"`
	DurationMS     int      `json:"duration_ms"`
	LUFS           float64  `json:"lufs"`
	TruePeakDBTP   float64  `json:"true_peak_dbtp"`
	TextSHA256     string   `json:"text_sha256"`
	AttributionIDs []string `json:"attribution_ids"`
	VoiceID        string   `json:"voice_id"`
	ReviewStatus   string   `json:"review_status"`
}

// AudioChecksums summarizes SHA256SUMS metadata for an audio pack.
type AudioChecksums struct {
	Algorithm  string `json:"algorithm"`
	File       string `json:"file"`
	TotalClips int    `json:"total_clips"`
	TotalBytes int64  `json:"total_bytes"`
}

// ParseAudioManifest decodes JSON bytes into an AudioManifest and builds lookup indices.
func ParseAudioManifest(raw []byte) (*AudioManifest, error) {
	var m AudioManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	m.Index()
	return &m, nil
}

// Index builds deterministic lookup indices over m.Items.
func (m *AudioManifest) Index() {
	if m == nil {
		return
	}
	m.byWordBase = make(map[string][]string)
	m.byWordDemoBase = make(map[string][]string)
	m.byGrammarPoint = make(map[string][]string)
	for id, item := range m.Items {
		if item.Kind == "word" || strings.HasPrefix(id, "word:") {
			if base, isDemo := wordBaseKey(id); base != "" {
				if isDemo {
					m.byWordDemoBase[base] = append(m.byWordDemoBase[base], id)
				} else {
					m.byWordBase[base] = append(m.byWordBase[base], id)
				}
			}
		}
		if item.Kind == "grammar" || strings.HasPrefix(id, "grammar:") {
			if pointKey := grammarPointKey(id); pointKey != "" {
				m.byGrammarPoint[pointKey] = append(m.byGrammarPoint[pointKey], id)
			}
		}
	}
	for k := range m.byWordBase {
		slices.Sort(m.byWordBase[k])
	}
	for k := range m.byWordDemoBase {
		slices.Sort(m.byWordDemoBase[k])
	}
	for k := range m.byGrammarPoint {
		slices.Sort(m.byGrammarPoint[k])
	}
}

func wordBaseKey(id string) (base string, isDemo bool) {
	rest, ok := strings.CutPrefix(id, "word:")
	if !ok {
		return "", false
	}
	if stripped, demo := strings.CutSuffix(rest, ":demo"); demo {
		rest = stripped
		isDemo = true
	}
	if idx := strings.LastIndex(rest, "@p"); idx >= 0 && isASCIIDigits(rest[idx+2:]) {
		rest = rest[:idx]
	}
	return rest, isDemo
}

func grammarPointKey(id string) string {
	rest, ok := strings.CutPrefix(id, "grammar:")
	if !ok {
		return ""
	}
	if idx := strings.LastIndex(rest, ":ex"); idx > 0 && isASCIIDigits(rest[idx+3:]) {
		return rest[:idx]
	}
	return ""
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// SHA256Hex returns the lowercase hexadecimal SHA-256 digest of s.
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// AudioKanaID returns the deterministic item ID for a kana table entry.
func AudioKanaID(hira string) string {
	return "kana:" + hira
}

// AudioKanaFile returns the deterministic relative MP3 path for a kana key.
func AudioKanaFile(hira string) string {
	return "kana/" + SHA256Hex(AudioKanaID(hira))[:16] + ".mp3"
}

func canonicalWordPair(kanji, kana string) (string, string) {
	kanji = strings.TrimSpace(kanji)
	kana = strings.TrimSpace(kana)
	if kanji == "" {
		kanji = kana
	}
	if kana == "" {
		kana = kanji
	}
	return kanji, kana
}

// AudioWordID returns the deterministic item ID for a vocabulary word and optional pitch accent.
func AudioWordID(kanji, kana string, pitch []int) string {
	k, r := canonicalWordPair(kanji, kana)
	id := "word:" + k + "\t" + r
	if len(pitch) > 0 {
		id += fmt.Sprintf("@p%d", pitch[0])
	}
	return id
}

// AudioWordDemoID returns the deterministic item ID for a pitch-accent demonstration clip.
func AudioWordDemoID(kanji, kana string, pitch []int) string {
	return AudioWordID(kanji, kana, pitch) + ":demo"
}

// AudioWordFile returns the deterministic relative MP3 path for a word item ID.
func AudioWordFile(itemID string) string {
	return "words/" + SHA256Hex(itemID)[:16] + ".mp3"
}

// AudioExampleID returns the deterministic item ID for a plain-text Japanese example sentence.
func AudioExampleID(plainJP string) string {
	return "example:" + SHA256Hex(strings.TrimSpace(plainJP))[:16]
}

// AudioExampleFile returns the deterministic relative MP3 path for a plain-text example sentence.
func AudioExampleFile(plainJP string) string {
	return "examples/" + SHA256Hex("example:" + strings.TrimSpace(plainJP))[:16] + ".mp3"
}

// AudioReadingID returns the deterministic item ID for a graded reading sentence.
func AudioReadingID(source, articleID, revision string, idx int) string {
	return fmt.Sprintf("reading:%s:%s:%s:%d", source, articleID, revision, idx)
}

// AudioReadingFile returns the deterministic relative MP3 path for a graded reading sentence.
func AudioReadingFile(source, articleID, revision string, idx int) string {
	return fmt.Sprintf("reading/%s_%s_%s_%03d.mp3", source, articleID, revision, idx)
}

// AudioCounterID returns the deterministic item ID for a counter item's written form.
func AudioCounterID(written string) string {
	return "counter:" + strings.TrimSpace(written)
}

// AudioCounterFile returns the deterministic relative MP3 path for a counter item's written form.
func AudioCounterFile(written string) string {
	return "counters/" + SHA256Hex(AudioCounterID(written))[:16] + ".mp3"
}

// AudioGrammarID returns the deterministic item ID for a grammar example by point key and index.
func AudioGrammarID(pointKey string, idx int) string {
	return fmt.Sprintf("grammar:%s:ex%d", pointKey, idx)
}

// AudioGrammarFile returns the deterministic relative MP3 path for a grammar item ID.
func AudioGrammarFile(itemID string) string {
	return "grammar/" + SHA256Hex(itemID)[:16] + ".mp3"
}

// SanitizeAudioKana strips parenthetical textbook annotations, takes the primary
// slash-separated variant, and removes tilde/interpunct markers for TTS input.
func SanitizeAudioKana(raw string) string {
	var b strings.Builder
	depth := 0
	for _, r := range raw {
		switch r {
		case '（', '(':
			depth++
		case '）', ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	s := b.String()
	if i := strings.IndexAny(s, "／/"); i >= 0 {
		s = s[:i]
	}
	s = strings.NewReplacer("〜", "", "～", "", "~", "", "・", "").Replace(s)
	return strings.TrimSpace(s)
}

// SameSpokenKana reports whether two kana readings represent the same spoken form
// after folding katakana/hiragana and stripping textbook annotations.
func SameSpokenKana(a, b string) bool {
	sa := foldKana(SanitizeAudioKana(a))
	sb := foldKana(SanitizeAudioKana(b))
	return sa != "" && sa == sb
}

// VersionedAudioRef appends ?v=<rev> to file when rev is non-empty so immutable
// HTTP caching busts cleanly whenever clip bytes change.
func VersionedAudioRef(file, rev string) string {
	if file == "" || rev == "" {
		return file
	}
	if strings.Contains(file, "?") {
		return file
	}
	return file + "?v=" + rev
}

// LookupKana returns the versioned clip reference for a kana key.
func (m *AudioManifest) LookupKana(hira string) (string, bool) {
	if m == nil || len(m.Items) == 0 || hira == "" {
		return "", false
	}
	item, ok := m.Items[AudioKanaID(hira)]
	if !ok || item.File == "" {
		return "", false
	}
	return VersionedAudioRef(item.File, item.Rev), true
}

// LookupWord returns the versioned clip reference for a vocabulary entry,
// preferring an exact pitch-accent key and falling back to a pitchless or
// uniquely indexed base entry for the same kanji+kana pair.
func (m *AudioManifest) LookupWord(kanji, kana string, pitch []int) (string, bool) {
	if m == nil || len(m.Items) == 0 {
		return "", false
	}
	k, r := canonicalWordPair(kanji, kana)
	if k == "" && r == "" {
		return "", false
	}
	if item, ok := m.Items[AudioWordID(k, r, pitch)]; ok && item.File != "" {
		return VersionedAudioRef(item.File, item.Rev), true
	}
	if len(pitch) > 0 {
		if item, ok := m.Items[AudioWordID(k, r, nil)]; ok && item.File != "" {
			return VersionedAudioRef(item.File, item.Rev), true
		}
	}
	if candidates := m.byWordBase[k+"\t"+r]; len(candidates) > 0 {
		if item, ok := m.Items[candidates[0]]; ok && item.File != "" {
			return VersionedAudioRef(item.File, item.Rev), true
		}
	}
	return "", false
}

// LookupWordDemo returns the versioned pitch-demo clip reference and surface text
// for a vocabulary entry when available.
func (m *AudioManifest) LookupWordDemo(kanji, kana string, pitch []int) (ref, text string, ok bool) {
	if m == nil || len(m.Items) == 0 {
		return "", "", false
	}
	k, r := canonicalWordPair(kanji, kana)
	if k == "" && r == "" {
		return "", "", false
	}
	if item, found := m.Items[AudioWordDemoID(k, r, pitch)]; found && item.File != "" {
		return VersionedAudioRef(item.File, item.Rev), item.Text, true
	}
	if len(pitch) > 0 {
		if item, found := m.Items[AudioWordDemoID(k, r, nil)]; found && item.File != "" {
			return VersionedAudioRef(item.File, item.Rev), item.Text, true
		}
	}
	if candidates := m.byWordDemoBase[k+"\t"+r]; len(candidates) > 0 {
		if item, found := m.Items[candidates[0]]; found && item.File != "" {
			return VersionedAudioRef(item.File, item.Rev), item.Text, true
		}
	}
	return "", "", false
}

// LookupExample returns the versioned clip reference for a Japanese example
// sentence after stripping furigana annotations and verifying text_sha256.
func (m *AudioManifest) LookupExample(jp string) (string, bool) {
	if m == nil || len(m.Items) == 0 {
		return "", false
	}
	plain := strings.TrimSpace(PlainRuby(jp))
	if plain == "" {
		return "", false
	}
	item, ok := m.Items[AudioExampleID(plain)]
	if !ok || item.File == "" {
		return "", false
	}
	if item.TextSHA256 != "" && item.TextSHA256 != SHA256Hex(plain) {
		return "", false
	}
	return VersionedAudioRef(item.File, item.Rev), true
}

// LookupReading returns the versioned clip reference for a reading sentence
// when its text_sha256 matches plainJP.
func (m *AudioManifest) LookupReading(source, articleID, revision string, idx int, plainJP string) (string, bool) {
	if m == nil || len(m.Items) == 0 {
		return "", false
	}
	plain := strings.TrimSpace(plainJP)
	if plain == "" {
		return "", false
	}
	item, ok := m.Items[AudioReadingID(source, articleID, revision, idx)]
	if !ok || item.File == "" {
		return "", false
	}
	if item.TextSHA256 != SHA256Hex(plain) {
		return "", false
	}
	return VersionedAudioRef(item.File, item.Rev), true
}

// LookupCounter returns the versioned clip reference for a counter item.
func (m *AudioManifest) LookupCounter(written string) (string, bool) {
	if m == nil || len(m.Items) == 0 || strings.TrimSpace(written) == "" {
		return "", false
	}
	item, ok := m.Items[AudioCounterID(written)]
	if !ok || item.File == "" {
		return "", false
	}
	return VersionedAudioRef(item.File, item.Rev), true
}

// LookupGrammar returns the versioned clip reference for a grammar example,
// matching by pointKey and text_sha256 before falling back to LookupExample.
func (m *AudioManifest) LookupGrammar(pointKey, jp string) (string, bool) {
	if m == nil || len(m.Items) == 0 {
		return "", false
	}
	plain := strings.TrimSpace(PlainRuby(jp))
	if plain == "" {
		return "", false
	}
	wantHash := SHA256Hex(plain)
	for _, id := range m.byGrammarPoint[pointKey] {
		item, ok := m.Items[id]
		if ok && item.File != "" && item.TextSHA256 == wantHash {
			return VersionedAudioRef(item.File, item.Rev), true
		}
	}
	return m.LookupExample(plain)
}
