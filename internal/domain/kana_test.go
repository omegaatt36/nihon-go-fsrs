package domain

import (
	"slices"
	"testing"
)

func TestGojuonCount(t *testing.T) {
	if got, want := len(Gojuon), 46; got != want {
		t.Fatalf("Gojuon has %d kana, want %d (modern gojuon)", got, want)
	}
	for _, k := range Gojuon {
		if k.Kind != KindSeion {
			t.Fatalf("Gojuon entry %+v must be seion, got %q", k, k.Kind)
		}
	}
	assertNoDupRomaji(t, "Gojuon", Gojuon)
	assertEntriesComplete(t, "Gojuon", Gojuon)
}

func TestDakuonHandakuon(t *testing.T) {
	if got, want := len(Dakuon), 20; got != want {
		t.Fatalf("Dakuon has %d kana, want %d", got, want)
	}
	if got, want := len(Handakuon), 5; got != want {
		t.Fatalf("Handakuon has %d kana, want %d", got, want)
	}
	for _, k := range Dakuon {
		if k.Kind != KindDakuon {
			t.Fatalf("Dakuon entry %+v must be dakuon", k)
		}
	}
	for _, k := range Handakuon {
		if k.Kind != KindHandakuon {
			t.Fatalf("Handakuon entry %+v must be handakuon", k)
		}
	}
}

func TestYoonCount(t *testing.T) {
	if got, want := len(Yoon), 33; got != want {
		t.Fatalf("Yoon has %d kana, want %d", got, want)
	}
	for _, k := range Yoon {
		if k.Kind != KindYoon {
			t.Fatalf("Yoon entry %+v must be yoon", k)
		}
	}
}

func TestGaikokuCount(t *testing.T) {
	if got, want := len(Gaikoku), 23; got != want {
		t.Fatalf("Gaikoku has %d kana, want %d", got, want)
	}
	for _, k := range Gaikoku {
		if k.Kind != KindGaikoku {
			t.Fatalf("Gaikoku entry %+v must be gaikoku", k)
		}
		if k.Hiragana != k.Katakana {
			t.Fatalf("Gaikoku entry %+v is katakana-only: Hiragana must repeat the katakana spelling (it is the ItemKey/audio key)", k)
		}
	}
}

// Hepburn collapses づ/ず to "zu" and ぢ/ディ to "di", so All is not required
// to have unique romaji.
func TestAllCoversEveryKind(t *testing.T) {
	if got, want := len(All), 46+20+5+33+23; got != want {
		t.Fatalf("All has %d kana, want %d", got, want)
	}
	seen := map[KanaKind]int{}
	for _, k := range All {
		seen[k.Kind]++
	}
	if seen[KindSeion] != 46 || seen[KindDakuon] != 20 || seen[KindHandakuon] != 5 || seen[KindYoon] != 33 || seen[KindGaikoku] != 23 {
		t.Fatalf("All kind distribution = %+v, want 46/20/5/33/23", seen)
	}
	assertEntriesComplete(t, "All", All)
}

func TestKanaCharPerMode(t *testing.T) {
	k := Kana{Hiragana: "ふ", Katakana: "フ", Romaji: "fu", Kind: KindSeion}

	if got := k.Char(ModeHiragana); got != "ふ" {
		t.Errorf("Char(hiragana) = %q, want ふ", got)
	}
	if got := k.Char(ModeKatakana); got != "フ" {
		t.Errorf("Char(katakana) = %q, want フ", got)
	}
	if got := k.Char("nonsense"); got != "ふ" {
		t.Errorf("Char(unknown) = %q, want ふ", got)
	}
}

func TestModeValid(t *testing.T) {
	if !ModeHiragana.Valid() || !ModeKatakana.Valid() {
		t.Fatal("known modes must be valid")
	}
	if Mode("").Valid() {
		t.Fatal("empty mode must be invalid")
	}
}

func TestDirectionValid(t *testing.T) {
	for _, d := range []Direction{DirectionForward, DirectionReverse, DirectionListening, DirectionWriting} {
		if !d.Valid() {
			t.Errorf("direction %q must be valid", d)
		}
	}
	if Direction("").Valid() {
		t.Fatal("empty direction must be invalid")
	}
	if got := DirectionListening.Label(); got != "聽音 → 假名" {
		t.Errorf("listening label = %q, want 聽音 → 假名", got)
	}
}

func TestKanaSetMatches(t *testing.T) {
	cases := []struct {
		set  KanaSet
		kind KanaKind
		want bool
	}{
		{SetAll, KindSeion, true},
		{SetAll, KindYoon, true},
		{SetSeion, KindSeion, true},
		{SetSeion, KindDakuon, false},
		{SetDakuon, KindDakuon, true},
		{SetDakuon, KindHandakuon, true},
		{SetDakuon, KindSeion, false},
		{SetYoon, KindYoon, true},
		{SetYoon, KindSeion, false},
		{SetGaikoku, KindGaikoku, true},
		{SetGaikoku, KindYoon, false},
		{SetGaikoku, KindSeion, false},
		{SetAll, KindGaikoku, true},
	}
	for _, c := range cases {
		if got := c.set.Matches(c.kind); got != c.want {
			t.Errorf("%s.Matches(%s) = %v, want %v", c.set, c.kind, got, c.want)
		}
	}
}

func TestKanaSetValid(t *testing.T) {
	for _, s := range []KanaSet{SetSeion, SetDakuon, SetYoon, SetGaikoku, SetAll} {
		if !s.Valid() {
			t.Errorf("set %q must be valid", s)
		}
	}
	if KanaSet("").Valid() {
		t.Fatal("empty set must be invalid")
	}
}

// A romaji typo would silently disable a confusable group forever instead of
// erroring loudly.
func TestConfusableTablesRomajiExistInAll(t *testing.T) {
	known := make(map[string]struct{}, len(All))
	for _, k := range All {
		known[k.Romaji] = struct{}{}
	}
	for label, table := range map[string][][]string{
		"hiraganaConfusables": hiraganaConfusables,
		"katakanaConfusables": katakanaConfusables,
	} {
		for _, group := range table {
			for _, r := range group {
				if _, ok := known[r]; !ok {
					t.Errorf("%s: romaji %q in group %v is not present in domain.All", label, r, group)
				}
			}
		}
	}
}

func TestConfusableTablesGroupsHaveAtLeastTwoMembers(t *testing.T) {
	for label, table := range map[string][][]string{
		"hiraganaConfusables": hiraganaConfusables,
		"katakanaConfusables": katakanaConfusables,
	} {
		for _, group := range table {
			if len(group) < 2 {
				t.Errorf("%s: group %v has fewer than two members", label, group)
			}
		}
	}
}

// "sa" deliberately sits in two groups, so this pins the union over every
// matching group rather than the first match alone.
func TestConfusableRomajiUnionsAcrossGroups(t *testing.T) {
	got := ConfusableRomaji(ModeHiragana, "sa")
	for _, want := range []string{"chi", "ki"} {
		if !slices.Contains(got, want) {
			t.Fatalf("ConfusableRomaji(hiragana, %q) = %v, want it to contain %q", "sa", got, want)
		}
	}
	if slices.Contains(got, "sa") {
		t.Fatalf("ConfusableRomaji(hiragana, %q) = %v must not contain the queried romaji itself", "sa", got)
	}
}

// さ/ち are shape-confusable in hiragana while サ/チ are not in katakana.
// Visual similarity does not transfer across syllabaries.
func TestConfusableRomajiSyllabariesAreIndependent(t *testing.T) {
	if got := ConfusableRomaji(ModeHiragana, "sa"); !slices.Contains(got, "chi") {
		t.Fatalf("hiragana sa/chi must be confusable, got %v", got)
	}
	if got := ConfusableRomaji(ModeKatakana, "sa"); slices.Contains(got, "chi") {
		t.Fatalf("katakana sa/chi must NOT be confusable (no such group), got %v", got)
	}
}

// Callers treat an empty result as "no similar pool here", never as an error.
func TestConfusableRomajiUnknownReturnsNil(t *testing.T) {
	if got := ConfusableRomaji(ModeHiragana, "nonexistent-romaji"); len(got) != 0 {
		t.Fatalf("ConfusableRomaji for an unmodeled romaji = %v, want empty", got)
	}
}

// Mirrors Kana.Char: any mode other than ModeKatakana is treated as hiragana.
func TestConfusableRomajiUnknownModeFallsBackToHiragana(t *testing.T) {
	got := ConfusableRomaji(Mode("garbage"), "sa")
	want := ConfusableRomaji(ModeHiragana, "sa")
	if !slices.Equal(sortedCopy(got), sortedCopy(want)) {
		t.Fatalf("ConfusableRomaji(garbage, sa) = %v, want it to match hiragana fallback %v", got, want)
	}
}

func sortedCopy(s []string) []string {
	out := append([]string(nil), s...)
	slices.Sort(out)
	return out
}

func assertEntriesComplete(t *testing.T, label string, kanas []Kana) {
	t.Helper()
	for _, k := range kanas {
		if k.Hiragana == "" || k.Katakana == "" || k.Romaji == "" {
			t.Fatalf("%s: incomplete kana entry: %+v", label, k)
		}
		if !k.Kind.Valid() {
			t.Fatalf("%s: entry %+v has invalid kind %q", label, k, k.Kind)
		}
	}
}

func assertNoDupRomaji(t *testing.T, label string, kanas []Kana) {
	t.Helper()
	seen := make(map[string]struct{}, len(kanas))
	for _, k := range kanas {
		if _, dup := seen[k.Romaji]; dup {
			t.Fatalf("%s: duplicate romaji %q", label, k.Romaji)
		}
		seen[k.Romaji] = struct{}{}
	}
}

func TestPracticeModeKeepsLoanwordSoundsInKatakana(t *testing.T) {
	tests := []struct {
		name string
		got  Mode
		want Mode
	}{
		{"seion set keeps hiragana", SetSeion.PracticeMode(ModeHiragana), ModeHiragana},
		{"all set keeps hiragana", SetAll.PracticeMode(ModeHiragana), ModeHiragana},
		{"loanword set uses katakana", SetGaikoku.PracticeMode(ModeHiragana), ModeKatakana},
		{"seion kana keeps hiragana", Gojuon[0].PracticeMode(ModeHiragana), ModeHiragana},
		{"loanword kana uses katakana", Gaikoku[0].PracticeMode(ModeHiragana), ModeKatakana},
		{"katakana stays katakana", Gojuon[0].PracticeMode(ModeKatakana), ModeKatakana},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("PracticeMode = %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestIsLoanwordKey(t *testing.T) {
	for _, k := range All {
		if got, want := IsLoanwordKey(k.ItemKey()), k.Kind == KindGaikoku; got != want {
			t.Errorf("IsLoanwordKey(%s) = %v, want %v", k.ItemKey(), got, want)
		}
	}
}
