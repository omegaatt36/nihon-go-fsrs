package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestOnyomiKanjiTable(t *testing.T) {
	seen := make(map[string]bool)
	for _, k := range OnyomiKanjiTable {
		if !IsKanjiChar(k.Char) || seen[k.Char] {
			t.Errorf("%q is not one kanji, or listed twice", k.Char)
		}
		seen[k.Char] = true
		if len(k.On) == 0 || Zhuyin(k.Pinyin) == "" {
			t.Errorf("%s: on'yomi %v, pinyin %q", k.Char, k.On, k.Pinyin)
		}
		for _, on := range k.On {
			if foldKana(on) == on || !kanaOnly(on) {
				t.Errorf("%s: on'yomi %q is not katakana", k.Char, on)
			}
		}
		if !strings.Contains(k.Word, k.Char) || !kanaOnly(k.WordReading) || foldKana(k.WordReading) != k.WordReading {
			t.Errorf("%s: word %q（%s）", k.Char, k.Word, k.WordReading)
		}
	}
}

// The kanji drill teaches the same N5 kanji, so the two must not disagree.
func TestOnyomiKanjiMatchTheKanjiDrill(t *testing.T) {
	starter := make(map[string]Kanji)
	for _, k := range StarterKanji {
		starter[k.Char] = k
	}
	shared := 0
	for _, k := range OnyomiKanjiTable {
		other, ok := starter[k.Char]
		if !ok {
			continue
		}
		shared++
		if k.Pinyin != other.Pinyin {
			t.Errorf("%s: pinyin %q, the kanji drill has %q", k.Char, k.Pinyin, other.Pinyin)
		}
		for _, on := range other.On {
			if !slices.Contains(k.On, on) {
				t.Errorf("%s: on'yomi %v lack %s of the kanji drill", k.Char, k.On, on)
			}
		}
	}
	if shared != len(StarterKanji) {
		t.Errorf("%d of the kanji drill's %d kanji are in the table", shared, len(StarterKanji))
	}
}

// docs/drills.md quotes these counts.
func TestOnyomiRuleHitRates(t *testing.T) {
	want := map[string][2]int{
		"n": {93, 93}, "ng": {77, 77}, "k": {43, 44}, "h": {19, 24}, "jqx": {79, 79}, "t": {20, 24}, "f": {13, 13}, "ao": {24, 26}, "ian": {20, 23}, "p": {11, 12},
	}
	for _, r := range OnyomiRules {
		total, misses := len(r.Kanji()), len(r.Exceptions())
		if got := [2]int{total - misses, total}; got != want[r.ID] {
			t.Errorf("rule %s holds for %v, want %v", r.ID, got, want[r.ID])
		}
	}
	if len(want) != len(OnyomiRules) {
		t.Errorf("%d rules, want %d", len(OnyomiRules), len(want))
	}
}

func TestOnyomiRulesAskFairQuestions(t *testing.T) {
	for _, r := range OnyomiRules {
		if got, ok := OnyomiRuleByID(r.ID); !ok || got.ID != r.ID {
			t.Errorf("rule %s is not found by its ID", r.ID)
		}
		if r.From == "" || r.FromEN == "" || r.To == "" || r.ToEN == "" || r.Text == "" || r.TextEN == "" {
			t.Errorf("rule %s lacks a text", r.ID)
		}
		exceptions := r.Exceptions()
		if len(r.expected) != len(exceptions) {
			t.Errorf("rule %s names the expected reading of %d exceptions, has %d", r.ID, len(r.expected), len(exceptions))
		}
		for _, k := range r.Kanji() {
			if r.ByTaiwanese && k.Taiwanese == "" {
				t.Errorf("rule %s: %s has no Taiwanese reading", r.ID, k.Char)
			}
			options := r.Options(k)
			if sorted := slices.Sorted(slices.Values(options)); len(options) != onyomiOptionCount || len(slices.Compact(sorted)) != onyomiOptionCount {
				t.Errorf("rule %s: %s offers %v, want four different readings", r.ID, k.Char, options)
			}
			var fitting []string
			for _, on := range options {
				if r.Agrees(k, on) {
					fitting = append(fitting, on)
				}
			}
			want := k.On[0]
			if !r.Follows(k) {
				want = r.expected[k.Char]
			}
			if !slices.Equal(fitting, []string{want}) {
				t.Errorf("rule %s: %v fit the rule for %s, want only %s of %v", r.ID, fitting, k.Char, want, options)
			}
			// Another reading of the kanji is only offered when the rule leads there.
			for _, on := range options[1:] {
				if slices.Contains(k.On, on) && on != r.expected[k.Char] {
					t.Errorf("rule %s: %s is a reading of %s, so it cannot be a wrong option", r.ID, on, k.Char)
				}
			}
		}
	}
}

func TestOnyomiRuleKanjiOf(t *testing.T) {
	r, _ := OnyomiRuleByID("n")
	if k, ok := r.KanjiOf("山"); !ok || k.On[0] != "サン" {
		t.Errorf("KanjiOf(山) = %+v, %v", k, ok)
	}
	if _, ok := r.KanjiOf("東"); ok {
		t.Error("東 ends in -ng, so the -n rule must not cover it")
	}
	if _, ok := r.KanjiOf("龍"); ok {
		t.Error("a kanji outside the table is covered")
	}
}
