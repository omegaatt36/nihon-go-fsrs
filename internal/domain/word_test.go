package domain

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestStarterWords(t *testing.T) {
	if len(StarterWords) == 0 {
		t.Fatal("StarterWords is empty")
	}
	audioRE := regexp.MustCompile(`^[0-9a-f]{32}\.mp3$`)
	seen := map[string]struct{}{}
	var n5, n4 int
	for _, w := range StarterWords {
		if w.Kanji == "" || w.Kana == "" {
			t.Fatalf("incomplete word entry: %+v", w)
		}
		if !w.Level.Valid() {
			t.Fatalf("entry %+v has invalid level %q", w, w.Level)
		}
		if w.Audio != "" && !audioRE.MatchString(w.Audio) {
			t.Fatalf("entry %+v has malformed audio reference %q", w, w.Audio)
		}
		key := w.Kanji + "\x1f" + w.Kana + "\x1f" + string(w.Level)
		if _, dup := seen[key]; dup {
			t.Fatalf("duplicate word entry: %+v", w)
		}
		seen[key] = struct{}{}
		switch w.Level {
		case LevelN5:
			n5++
		case LevelN4:
			n4++
		}
	}
	if n5 < 50 || n4 < 50 {
		t.Fatalf("expected at least 50 N5 and 50 N4 starter entries, got N5=%d N4=%d", n5, n4)
	}
}

// (Kanji, Kana) uniqueness backs a stable item key and must hold independent
// of Romaji or Level.
func TestStarterWordsKanjiKanaUnique(t *testing.T) {
	seen := map[string]Word{}
	for _, w := range StarterWords {
		key := w.Kanji + "\x1f" + w.Kana
		if prev, dup := seen[key]; dup {
			t.Fatalf("duplicate (Kanji, Kana) = (%q, %q): %+v and %+v", w.Kanji, w.Kana, prev, w)
		}
		seen[key] = w
	}
}

// Unique (Kanji, Kana) pairs keep the level-filtered pools disjoint.
func TestStarterWordsN4PoolExcludesN5Duplicates(t *testing.T) {
	n5 := map[string]struct{}{}
	for _, w := range StarterWords {
		if SetN5.Matches(w.Level) {
			n5[w.Kanji+"\x1f"+w.Kana] = struct{}{}
		}
	}
	for _, w := range StarterWords {
		if !SetN4.Matches(w.Level) {
			continue
		}
		if _, inN5 := n5[w.Kanji+"\x1f"+w.Kana]; inN5 {
			t.Fatalf("N4 pool contains (Kanji, Kana) = (%q, %q) also present in the N5 pool", w.Kanji, w.Kana)
		}
	}
}

func TestWordsKanjiNoAnkiMarkup(t *testing.T) {
	for _, w := range testFixtureWords() {
		if strings.ContainsAny(w.Kanji, "-()・,") {
			t.Fatalf("entry %+v has unstripped markup in Kanji", w)
		}
		if strings.ContainsAny(w.Kanji, "<>") {
			t.Fatalf("entry %+v has unstripped HTML residue in Kanji", w)
		}
	}
}

func TestWordsExampleJPNoHtmlMarkup(t *testing.T) {
	for _, w := range testFixtureWords() {
		if strings.ContainsAny(w.ExampleJP, "<>") {
			t.Fatalf("entry %+v has unstripped HTML residue in ExampleJP", w)
		}
	}
}

func TestWordsExampleJPCleaned(t *testing.T) {
	for _, w := range testFixtureWords() {
		if strings.Contains(w.ExampleJP, "▲") {
			t.Fatalf("entry %+v has unstripped leading marker in ExampleJP", w)
		}
	}
}

// Small kana (ゃゅょ) fold into the preceding mora instead of starting a new one.
func TestMorae(t *testing.T) {
	tests := []struct {
		name string
		kana string
		want []string
	}{
		{"empty", "", nil},
		{"no yoon", "みず", []string{"み", "ず"}},
		{"single yoon", "きょう", []string{"きょ", "う"}},
		{"multiple yoon", "しゅくだい", []string{"しゅ", "く", "だ", "い"}},
		{"katakana loanword yoon", "シャツ", []string{"シャ", "ツ"}},
		{"katakana small vowel", "パーティー", []string{"パ", "ー", "ティ", "ー"}},
		{"hiragana small vowel", "ふぁいる", []string{"ふぁ", "い", "る"}},
		{"leading small kana (malformed) does not panic", "ゃあ", []string{"ゃ", "あ"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Morae(tt.kana)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Morae(%q) = %v, want %v", tt.kana, got, tt.want)
			}
		})
	}
}

// Mora count, not rune count, drives vocab distractor similarity. きょう is
// 3 runes and only 2 morae, the case rune-counting gets wrong.
func TestMoraCount(t *testing.T) {
	tests := []struct {
		kana string
		want int
	}{
		{"", 0},
		{"だれ", 2},
		{"きょう", 2},
		{"のみもの", 4},
		{"ひこうき", 4},
		{"むっつ", 3},
		{"しゅくだい", 4},
		{"パーティー", 4},
	}
	for _, tt := range tests {
		if got := MoraCount(tt.kana); got != tt.want {
			t.Errorf("MoraCount(%q) = %d, want %d", tt.kana, got, tt.want)
		}
	}
	for _, w := range testFixtureWords() {
		if got, want := MoraCount(w.Kana), len(Morae(w.Kana)); got != want {
			t.Fatalf("MoraCount(%q) = %d disagrees with len(Morae(...)) = %d for %+v", w.Kana, got, want, w)
		}
	}
}

func TestWordHasKanji(t *testing.T) {
	tests := []struct {
		name string
		w    Word
		want bool
	}{
		{"distinct kanji and kana", Word{Kanji: "水", Kana: "みず"}, true},
		{"kanji with okurigana", Word{Kanji: "晴れる", Kana: "はれる"}, true},
		{"kana-only word, Kanji mirrors Kana", Word{Kanji: "おいしい", Kana: "おいしい"}, false},
		{"katakana loanword transliterated to hiragana", Word{Kanji: "サラダ", Kana: "さらだ"}, false},
		{"source deck pairs two different words", Word{Kanji: "テープ", Kana: "テープレコーダー"}, false},
		{"both empty", Word{}, false},
	}
	for _, tt := range tests {
		if got := tt.w.HasKanji(); got != tt.want {
			t.Errorf("%s: HasKanji() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Pinning the trivial predicate guards against a future third audio state
// landing on Word without updating the listening pool filter.
func TestWordHasAudio(t *testing.T) {
	tests := []struct {
		name string
		w    Word
		want bool
	}{
		{"audio clip present", Word{Kanji: "水", Kana: "みず", Audio: "abc.mp3"}, true},
		{"audio clip empty", Word{Kanji: "水", Kana: "みず", Audio: ""}, false},
		{"zero-value Word, no Audio set", Word{}, false},
		{"representative audio-less starter entry", StarterWords[0], false},
	}
	for _, tt := range tests {
		if got := tt.w.HasAudio(); got != tt.want {
			t.Errorf("%s: HasAudio() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestWordsAudioMatchesHasAudio(t *testing.T) {
	var withAudio, audioLess int
	for _, w := range testFixtureWords() {
		if got, want := w.HasAudio(), w.Audio != ""; got != want {
			t.Fatalf("entry %+v: HasAudio() = %v, want Audio != \"\" = %v", w, got, want)
		}
		if w.HasAudio() {
			withAudio++
		} else {
			audioLess++
		}
	}
	if withAudio == 0 || audioLess == 0 {
		t.Fatalf("expected both audio (%d) and audio-less (%d) entries", withAudio, audioLess)
	}
}

func TestStarterWordsNoTilde(t *testing.T) {
	for _, w := range StarterWords {
		if strings.ContainsAny(w.Kanji, "〜～~") || strings.ContainsAny(w.Kana, "〜～~") {
			t.Errorf("entry %+v carries a bound-suffix tilde in a user-visible field", w)
		}
	}
}
