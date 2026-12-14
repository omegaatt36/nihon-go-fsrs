package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitKanjiVariants(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		// kana is the reading; only the nakaten branch consults it, so it
		// stays empty where it cannot affect the outcome.
		kana      string
		wantKanji string
		wantAlts  []string
	}{
		{
			name:      "hyphen prefix bound form",
			raw:       "-方",
			wantKanji: "方",
			wantAlts:  nil,
		},
		{
			name:      "hyphen prefix multi-char bound form",
			raw:       "-箇月",
			wantKanji: "箇月",
			wantAlts:  nil,
		},
		{
			name:      "parenthesized optional prefix",
			raw:       "(-)なさる",
			wantKanji: "なさる",
			wantAlts:  nil,
		},
		{
			name:      "trailing parenthesized optional suffix",
			raw:       "けれど(も)",
			wantKanji: "けれど",
			wantAlts:  []string{"けれども"},
		},
		{
			name:      "trailing parenthesized optional suffix, kanji",
			raw:       "二十(歳)",
			wantKanji: "二十",
			wantAlts:  []string{"二十歳"},
		},
		{
			name:      "nakaten separated variants, two forms",
			raw:       "会う・逢う・遭う",
			wantKanji: "会う",
			wantAlts:  []string{"逢う", "遭う"},
		},
		{
			name:      "nakaten separated variants, three forms",
			raw:       "お祖母さん・お婆さん",
			wantKanji: "お祖母さん",
			wantAlts:  []string{"お婆さん"},
		},
		{
			name:      "comma+space separated variants, two forms",
			raw:       "あの, あのう",
			wantKanji: "あの",
			wantAlts:  []string{"あのう"},
		},
		{
			name:      "comma+space separated variants, longer forms",
			raw:       "やはり, やっぱり",
			wantKanji: "やはり",
			wantAlts:  []string{"やっぱり"},
		},
		{
			name:      "comma+space separated katakana variants",
			raw:       "ハンカチ, ハンカチーフ",
			wantKanji: "ハンカチ",
			wantAlts:  []string{"ハンカチーフ"},
		},
		{
			name:      "clean headword passes through unchanged",
			raw:       "水",
			wantKanji: "水",
			wantAlts:  nil,
		},
		{
			// The nakaten separates parts of one katakana compound, not two
			// spellings; the run-together reading tells the cases apart.
			name:      "nakaten inside a katakana compound is not a variant list",
			raw:       "テープ・レコーダー",
			kana:      "テープレコーダー",
			wantKanji: "テープレコーダー",
			wantAlts:  nil,
		},
		{
			name:      "nakaten compound, second example",
			raw:       "ボール・ペン",
			kana:      "ボールペン",
			wantKanji: "ボールペン",
			wantAlts:  nil,
		},
		{
			// Same delimiter, but the reading names only the first form, so
			// these really are alternatives.
			name:      "nakaten variants keep their split when the reading names one form",
			raw:       "会う・逢う・遭う",
			kana:      "あう",
			wantKanji: "会う",
			wantAlts:  []string{"逢う", "遭う"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotKanji, gotAlts := splitKanjiVariants(tt.raw, tt.kana)
			if gotKanji != tt.wantKanji {
				t.Errorf("splitKanjiVariants(%q) primary = %q, want %q", tt.raw, gotKanji, tt.wantKanji)
			}
			if !reflect.DeepEqual(gotAlts, tt.wantAlts) {
				t.Errorf("splitKanjiVariants(%q) alts = %#v, want %#v", tt.raw, gotAlts, tt.wantAlts)
			}
		})
	}
}

// internal/domain's word-table invariants rely on this no-residue behavior.
func TestSplitKanjiVariantsNoResidualMarkup(t *testing.T) {
	raws := []string{
		"-方", "-界", "-箇月", "(-)なさる", "けれど(も)", "じゃ(あ)",
		"デパート(メントストア)", "二十(歳)", "日曜(日)", "会う・逢う・遭う",
		"お祖母さん・お婆さん", "捕まえる・掴まえる・捉まえる",
		"あの, あのう", "やはり, やっぱり", "大きい, 大きな", "皆さま, 皆さん",
	}
	for _, raw := range raws {
		primary, _ := splitKanjiVariants(raw, "")
		if strings.ContainsAny(primary, "-()・,") {
			t.Errorf("splitKanjiVariants(%q) primary = %q still contains markup", raw, primary)
		}
	}
}

func TestStripTagsInline(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "kanji with trailing base64 img tag",
			in:   "西洋<img src=\"data:image/bmp;base64,Qk3eAAAA==\" alt=\"?\"/>",
			want: "西洋",
		},
		{
			name: "example jp with furigana sub tags keeps readings compact",
			in:   "▲ 厩[うまや](<sub>う</sub><sub>ま</sub><sub>や</sub>)から 馬[うま]を 引き出[ひきだ]す。",
			want: "▲ 厩[うまや](うまや)から 馬[うま]を 引き出[ひきだ]す。",
		},
		{
			name: "entities are unescaped",
			in:   "A &amp; B",
			want: "A & B",
		},
		{
			name: "plain text passes through",
			in:   "水",
			want: "水",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripTagsInline(tt.in); got != tt.want {
				t.Errorf("stripTagsInline(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormalizeExample(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "leading marker with following space is stripped, inner space kept",
			in:   "▲ ご飯[ごはん]をおいしく 炊[た]くにはコツがある。",
			want: "ご飯[ごはん]をおいしく 炊[た]くにはコツがある。",
		},
		{
			name: "leading marker with no following space",
			in:   "▲あいつが 犯人[はんにん]だよきっと。",
			want: "あいつが 犯人[はんにん]だよきっと。",
		},
		{
			name: "no leading marker, delimiter spaces all preserved",
			in:   "石油[せきゆ]はまだしばらくは 高値[たかね]が 続[つづ]くでしょう。",
			want: "石油[せきゆ]はまだしばらくは 高値[たかね]が 続[つづ]くでしょう。",
		},
		{
			name: "single ruby group, nothing to strip",
			in:   "水[みず]",
			want: "水[みず]",
		},
		{
			name: "plain sentence, no ruby markup at all",
			in:   "さっきから。",
			want: "さっきから。",
		},
		{
			name: "leading and trailing whitespace is trimmed, inner space kept",
			in:   "  水[みず]を 飲[の]む。  ",
			want: "水[みず]を 飲[の]む。",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeExample(tt.in); got != tt.want {
				t.Errorf("normalizeExample(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestTruncateEnglish(t *testing.T) {
	short := "a manner; a way; a method."
	if got := truncateEnglish(short); got != short {
		t.Errorf("truncateEnglish(short) = %q, want unchanged %q", got, short)
	}

	// Built so the '.' lands well before the cutoff, forcing a
	// sentence-boundary truncation.
	sentence := "This is a short first sentence."
	filler := strings.Repeat("x", 220)
	long := sentence + " " + filler
	got := truncateEnglish(long)
	if !strings.HasPrefix(got, sentence) {
		t.Fatalf("truncateEnglish result %q does not start with the first sentence %q", got, sentence)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncateEnglish result %q should end with an ellipsis", got)
	}
	if len([]rune(got)) > maxEnglishLen+1 { // +1 for the appended ellipsis rune
		t.Fatalf("truncateEnglish result is %d runes, want <= %d", len([]rune(got)), maxEnglishLen+1)
	}

	// No period anywhere falls back to a hard cut plus ellipsis.
	noPeriod := strings.Repeat("y", 500)
	got = truncateEnglish(noPeriod)
	if len([]rune(got)) != maxEnglishLen+1 {
		t.Fatalf("truncateEnglish(noPeriod) = %d runes, want %d", len([]rune(got)), maxEnglishLen+1)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncateEnglish(noPeriod) should end with an ellipsis, got %q", got)
	}
}

func TestDedupCrossDeckSameGloss(t *testing.T) {
	words := []word{
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Level: "N4"},
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "water", Level: "N5"},
	}
	got := dedupCrossDeck(words)
	if len(got) != 1 {
		t.Fatalf("dedupCrossDeck: got %d entries, want 1", len(got))
	}
	if got[0].Level != "N5" {
		t.Fatalf("dedupCrossDeck: kept Level = %q, want N5 (lower level wins)", got[0].Level)
	}
	if got[0].Simple != "water" {
		t.Fatalf("dedupCrossDeck: Simple = %q, want unchanged %q", got[0].Simple, "water")
	}
}

// Polysemous case: both glosses survive, merged with the kept N5 side first.
func TestDedupCrossDeckDivergentGloss(t *testing.T) {
	words := []word{
		{Kanji: "上げる・挙げる", Kana: "あげる", Romaji: "ageru", Simple: "to rise", Level: "N4"},
		{Kanji: "上げる・挙げる", Kana: "あげる", Romaji: "ageru", Simple: "to give", Level: "N5"},
	}
	got := dedupCrossDeck(words)
	if len(got) != 1 {
		t.Fatalf("dedupCrossDeck: got %d entries, want 1", len(got))
	}
	want := "to give; to rise"
	if got[0].Simple != want {
		t.Fatalf("dedupCrossDeck: Simple = %q, want %q", got[0].Simple, want)
	}
	if got[0].Level != "N5" {
		t.Fatalf("dedupCrossDeck: kept Level = %q, want N5", got[0].Level)
	}
}

func TestDedupCrossDeckFieldFallback(t *testing.T) {
	words := []word{
		{
			Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire",
			English: "fire, flame", ExampleJP: "火が強い。", ExampleEN: "The fire is strong.",
			Audio: "deadbeef.mp3", Level: "N4",
		},
		{Kanji: "火", Kana: "ひ", Romaji: "hi", Simple: "fire", Level: "N5"}, // N5 side thin on purpose
	}
	got := dedupCrossDeck(words)
	if len(got) != 1 {
		t.Fatalf("dedupCrossDeck: got %d entries, want 1", len(got))
	}
	w := got[0]
	if w.Level != "N5" {
		t.Fatalf("dedupCrossDeck: kept Level = %q, want N5", w.Level)
	}
	if w.English != "fire, flame" {
		t.Errorf("English = %q, want fallback to N4 value", w.English)
	}
	if w.ExampleJP != "火が強い。" {
		t.Errorf("ExampleJP = %q, want fallback to N4 value", w.ExampleJP)
	}
	if w.ExampleEN != "The fire is strong." {
		t.Errorf("ExampleEN = %q, want fallback to N4 value", w.ExampleEN)
	}
	if w.Audio != "deadbeef.mp3" {
		t.Errorf("Audio = %q, want fallback to N4 value", w.Audio)
	}
}

// TestDedupCrossDeckNoDuplicates asserts unique (Kanji, Kana) pairs pass
// through untouched, in first-seen order.
func TestDedupCrossDeckNoDuplicates(t *testing.T) {
	words := []word{
		{Kanji: "水", Kana: "みず", Level: "N5"},
		{Kanji: "火", Kana: "ひ", Level: "N5"},
		{Kanji: "木", Kana: "き", Level: "N4"},
	}
	got := dedupCrossDeck(words)
	if len(got) != 3 {
		t.Fatalf("dedupCrossDeck: got %d entries, want 3", len(got))
	}
	for i, w := range words {
		if got[i].Kanji != w.Kanji || got[i].Kana != w.Kana {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], w)
		}
	}
}

// Guards against inert corrections: a key that stops matching silently stops
// applying, and 歩く would go back to conjugating as ありいて.
func TestCorrectKana(t *testing.T) {
	for key, want := range kanaCorrections {
		kanji, kana, ok := strings.Cut(key, "\t")
		if !ok {
			t.Fatalf("kanaCorrections key %q is not a Kanji\\tKana pair", key)
		}
		if kana == want {
			t.Errorf("kanaCorrections[%q] = %q, which is a no-op", key, want)
		}
		if got := correctKana(kanji, kana); got != want {
			t.Errorf("correctKana(%q, %q) = %q, want %q", kanji, kana, got, want)
		}
	}
	if got := correctKana("書く", "かく"); got != "かく" {
		t.Errorf("correctKana on an uncorrected pair = %q, want it unchanged", got)
	}
}

// Repairs readings the decks mechanically transliterated into hiragana, which
// turned kanji→reading into a transcription drill.
func TestCorrectLoanwordKana(t *testing.T) {
	tests := []struct {
		name  string
		kanji string
		kana  string
		want  string
	}{
		{"mechanical transliteration is replaced", "サラダ", "さらだ", "サラダ"},
		{"prolonged mark survives the round trip", "スーツケース", "すーつけーす", "スーツケース"},
		{"already correct katakana reading is untouched", "テープ", "テープ", "テープ"},
		{"kanji headword is untouched", "水", "みず", "みず"},
		{"hiragana headword is untouched", "おいしい", "おいしい", "おいしい"},
		{"mixed script headword is untouched", "消しゴム", "けしごむ", "けしごむ"},
		{
			// Not a transliteration of its own headword, so repairing it is
			// not this function's job.
			name:  "katakana headword with an unrelated reading is untouched",
			kanji: "テープ", kana: "テープレコーダー", want: "テープレコーダー",
		},
		{"empty headword", "", "さらだ", "さらだ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := correctLoanwordKana(tt.kanji, tt.kana); got != tt.want {
				t.Errorf("correctLoanwordKana(%q, %q) = %q, want %q", tt.kanji, tt.kana, got, tt.want)
			}
		})
	}
}

// U+301C WAVE DASH once missed the tilde set, shipping bound suffixes as a
// dash to read. All three tilde spellings must strip.
func TestStripTildeWaveDash(t *testing.T) {
	for _, raw := range []string{"〜さん", "～さん", "~さん"} {
		if got := stripTilde(raw); got != "さん" {
			t.Errorf("stripTilde(%q) = %q, want %q", raw, got, "さん")
		}
	}
}

// The N5 deck names its pronunciation column 发音 while other levels use 発音.
// Aliasing only the Japanese form once silently dropped every N5 clip.
func TestParseNotePronunciationAliases(t *testing.T) {
	tests := []struct {
		name   string
		fields []string
	}{
		{
			name:   "japanese 発音 column (N1-N2 models)",
			fields: []string{"Expression", "假名", "声调", "中文释义", "例句", "惯用/関係", "同音", "Pronunciation", "日文释义", "例句翻译", "発音"},
		},
		{
			name:   "simplified 发音 column (N5 model)",
			fields: []string{"Expression", "假名", "声调", "中文释义", "例句", "惯用/関係", "同音", "Pronunciation", "日文释义", "例句翻译", "发音"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Pronunciation empty and the clip in the trailing column: the
			// exact shape N5 notes have.
			vals := make([]string, len(tt.fields))
			vals[0] = "会う"
			vals[1] = "あう"
			vals[10] = "[sound:あう.mp3]"
			rec := parseNote(strings.Join(vals, "\x1f"), tt.fields)

			if got := rec["audio_p"]; got != "[sound:あう.mp3]" {
				t.Errorf("rec[audio_p] = %q, want the [sound:] ref; the pronunciation column is unaliased", got)
			}
			if got := audioFilename(firstNonEmpty(rec["audio_p"], rec["audio"])); got != "あう.mp3" {
				t.Errorf("audioFilename = %q, want %q", got, "あう.mp3")
			}
		})
	}
}

func TestParsePitch(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []int
	}{
		{name: "flat", raw: "[0]", want: []int{0}},
		{name: "circled digit", raw: "①", want: []int{1}},
		{name: "last circled digit used by the decks", raw: "⑤", want: []int{5}},
		{name: "flat then drop", raw: "[0]③", want: []int{0, 3}},
		{name: "drop then flat", raw: "③[0]", want: []int{3, 0}},
		{name: "two drops", raw: "①②", want: []int{1, 2}},
		{name: "repeat is dropped", raw: "②②", want: []int{2}},
		{name: "empty placeholder", raw: "", want: nil},
		{name: "unrelated text", raw: "n/a", want: nil},
		{name: "unmarked zero is not an accent", raw: "0", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parsePitch(tt.raw); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parsePitch(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestMergeDuplicateKeepsPitch(t *testing.T) {
	tests := []struct {
		name          string
		kept, dropped []int
		want          []int
	}{
		{name: "kept wins", kept: []int{0}, dropped: []int{2}, want: []int{0}},
		{name: "falls back to the dropped duplicate", kept: nil, dropped: []int{2}, want: []int{2}},
		{name: "neither has one", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mergeDuplicate(word{Pitch: tt.kept}, word{Pitch: tt.dropped}).Pitch
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Pitch = %v, want %v", got, tt.want)
			}
		})
	}
}
