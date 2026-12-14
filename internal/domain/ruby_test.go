package domain

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Inputs keep the inter-word half-width spaces normalizeExample produces,
// because that is what ParseRuby sees at render time.
func TestParseRuby(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []RubySegment
	}{
		{
			name: "plain text, no ruby markup",
			in:   "さっきから。",
			want: []RubySegment{{Text: "さっきから。"}},
		},
		{
			name: "empty string",
			in:   "",
			want: nil,
		},
		{
			name: "single ruby group, nothing else",
			in:   "水[みず]",
			want: []RubySegment{{Text: "水", Reading: "みず"}},
		},
		{
			name: "single ruby group with trailing plain text, no delimiter needed",
			in:   "水[みず]を飲む。",
			want: []RubySegment{
				{Text: "水", Reading: "みず"},
				{Text: "を飲む。"},
			},
		},
		{
			name: "multiple ruby groups, each preceded by a delimiter space that must not survive",
			in:   "石油[せきゆ]はまだしばらくは 高値[たかね]が 続[つづ]くでしょう。",
			want: []RubySegment{
				{Text: "石油", Reading: "せきゆ"},
				{Text: "はまだしばらくは"},
				{Text: "高値", Reading: "たかね"},
				{Text: "が"},
				{Text: "続", Reading: "つづ"},
				{Text: "くでしょう。"},
			},
		},
		{
			name: "unclosed bracket at the start is treated as plain text, no panic",
			in:   "水を飲[む",
			want: []RubySegment{{Text: "水を飲[む"}},
		},
		{
			name: "unclosed bracket after a valid ruby group keeps the valid one",
			in:   "水[みず]を飲[む",
			want: []RubySegment{
				{Text: "水", Reading: "みず"},
				{Text: "を飲[む"},
			},
		},
		{
			name: "stray closing brackets with no opener are inert plain text",
			in:   "]]]",
			want: []RubySegment{{Text: "]]]"}},
		},
		{
			name: "multiple consecutive delimiter spaces are all dropped, not just the last",
			in:   "ab  cd[x]",
			want: []RubySegment{
				{Text: "ab"},
				{Text: "cd", Reading: "x"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseRuby(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseRuby(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

// Regression pin: walking backward from "[" through kanji mis-split 167 of
// 2845 real ruby groups, so one segment must span the whole word.
func TestParseRubyWordBoundaries(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want RubySegment // the one ruby segment expected among the output
	}{
		{
			name: "beautifying prefix ご飯",
			in:   "ご飯[ごはん]をおいしく 炊[た]くにはコツがある。",
			want: RubySegment{Text: "ご飯", Reading: "ごはん"},
		},
		{
			name: "demonstrative compound ついこの間",
			in:   "ついこの間[ついこのあいだ]のことでした。",
			want: RubySegment{Text: "ついこの間", Reading: "ついこのあいだ"},
		},
		{
			name: "okurigana-inclusive reading 真っ青",
			in:   "どうなさったんですか. お顔[おかお]の 色[いろ]が 真っ青[まっさお]ですよ。",
			want: RubySegment{Text: "真っ青", Reading: "まっさお"},
		},
		{
			name: "okurigana-inclusive reading 甘い物",
			in:   "彼女[かのじょ]は 甘い物[あまいもの]も 酒[さけ]も 両方[りょうほう] いける口[いけるくち]だ。",
			want: RubySegment{Text: "甘い物", Reading: "あまいもの"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			segs := ParseRuby(tt.in)
			var found []RubySegment
			for _, seg := range segs {
				if seg.Reading == tt.want.Reading {
					found = append(found, seg)
				}
			}
			if len(found) != 1 {
				t.Fatalf("ParseRuby(%q): reading %q appears in %d segments (%#v), want exactly 1",
					tt.in, tt.want.Reading, len(found), segs)
			}
			if found[0] != tt.want {
				t.Errorf("ParseRuby(%q) segment for reading %q = %#v, want %#v",
					tt.in, tt.want.Reading, found[0], tt.want)
			}
		})
	}
}

var bracketGroupRE = regexp.MustCompile(`\[[^\]]*\]`)

// Runs over the synthetic fixture corpus rather than a bare single line so
// multi-reading and okurigana patterns are exercised at scale.
func TestParseRubyCorpus(t *testing.T) {
	words := testFixtureWords()
	var groups int
	for _, w := range words {
		if w.ExampleJP == "" {
			continue
		}
		segs := ParseRuby(w.ExampleJP)

		var reconstructed strings.Builder
		for _, seg := range segs {
			if strings.Contains(seg.Text, " ") {
				t.Fatalf("entry %+v: ParseRuby segment Text %q contains a half-width space", w, seg.Text)
			}
			if strings.Contains(seg.Reading, " ") {
				t.Fatalf("entry %+v: ParseRuby segment Reading %q contains a half-width space", w, seg.Reading)
			}
			reconstructed.WriteString(seg.Text)
			if seg.Reading != "" {
				groups++
			}
		}

		want := strings.ReplaceAll(bracketGroupRE.ReplaceAllString(w.ExampleJP, ""), " ", "")
		if reconstructed.String() != want {
			t.Fatalf("entry %+v: ParseRuby Text concatenation = %q, want %q (source minus spaces and readings)",
				w, reconstructed.String(), want)
		}
	}
	if groups == 0 {
		t.Fatal("parsed zero ruby groups across fixture words — ParseRuby or the corpus is broken")
	}
	t.Logf("parsed %d ruby groups across %d fixture words", groups, len(words))
}

// ExampleJP round-trips through a hidden form field, so ParseRuby must stay
// panic-free on arbitrary bracket soup, not just one unclosed "[".
func TestParseRubyNeverPanics(t *testing.T) {
	inputs := []string{
		"[", "]", "[]", "][", "[[[[[", "]]]]]", "[a[b[c]d]e]",
		"漢字[かな", "漢字かな]", "[かな]漢字[", "水[み[ず]",
		" [かな]", "水[みず] ", "水  [みず]",
	}
	for _, in := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("ParseRuby(%q) panicked: %v", in, r)
				}
			}()
			ParseRuby(in)
		}()
	}
}
