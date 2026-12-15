package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func writeTatoebaFixture(t *testing.T, dir, name string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildGrammarExamples(t *testing.T) {
	dir := t.TempDir()
	writeTatoebaFixture(t, dir, "jpn_sentences_detailed.tsv",
		"1\tjpn\tこれは本です。\talice\t\\N\t\\N",
		"2\tjpn\tこの山は高いです。\tbob\t\\N\t\\N",
		"3\tjpn\tあの人はきれいです。\t\\N\t\\N\t\\N",
		"4\tjpn\t今日は行きたくないです。\tcarol\t\\N\t\\N",
		"5\tjpn\tそれは私の本です。\tdave\t\\N\t\\N",
		"6\tjpn\t駅はどこですか。\terin\t\\N\t\\N",
		"7\tjpn\tこれは本ですか？[ほん]\tfrank\t\\N\t\\N",
	)
	writeTatoebaFixture(t, dir, "eng_sentences_detailed.tsv",
		"101\teng\tThis is a book.\tgreg\t\\N\t\\N",
		"102\teng\tThis mountain is high.\thana\t\\N\t\\N",
		"103\teng\tThat person is pretty.\tian\t\\N\t\\N",
		"104\teng\tI don't want to go today.\tjo\t\\N\t\\N",
		"106\teng\tWhere is the station?\tkim\t\\N\t\\N",
	)
	writeTatoebaFixture(t, dir, "cmn_sentences_detailed.tsv", "201\tcmn\t这是书。\tlee\t\\N\t\\N")
	writeTatoebaFixture(t, dir, "links.csv", "1\t101", "1\t201", "2\t102", "3\t103", "4\t104", "6\t106", "7\t101")

	if !hasGrammarTatoebaFiles(dir) {
		t.Fatal("fixture should be usable")
	}
	sets, err := buildGrammarExamples(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]int{}
	byID := map[int]domain.GrammarExample{}
	for _, s := range sets {
		for _, e := range s.Examples {
			got[s.Key] = append(got[s.Key], e.ID)
			byID[e.ID] = e
		}
	}
	want := map[string][]int{
		"open-n5-desu":       {1, 6, 3},
		"open-n5-i-adj-desu": {2},
		"open-n5-takunai":    {4},
	}
	if len(got) != len(want) {
		t.Fatalf("points = %v, want %v", got, want)
	}
	for key, ids := range want {
		if !slices.Equal(got[key], ids) {
			t.Errorf("%s = %v, want %v (a Chinese translation first, then shorter)", key, got[key], ids)
		}
	}
	e := byID[1]
	if e.Author != "alice" || e.EN != "This is a book." || e.ENID != 101 || e.ENAuthor != "greg" || e.ZH != "這是書。" || e.ZHID != 201 || e.ZHAuthor != "lee" {
		t.Errorf("sentence 1 = %+v, want both translations with IDs and authors", e)
	}
	if e.Source != "Tatoeba" || e.License != "CC BY 2.0 FR" {
		t.Errorf("sentence 1 source = %q %q", e.Source, e.License)
	}
	if byID[3].Author != "" {
		t.Errorf("a \\N username should leave the author empty, got %q", byID[3].Author)
	}

	var b strings.Builder
	writeGrammarCredits(&b, sets)
	for _, want := range []string{"`open-n5-desu`", "ja #1 by alice; en #101 by greg; zh #201 by lee", "ja #3; en #103 by ian", "CC BY 2.0 FR"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("credits miss %q:\n%s", want, b.String())
		}
	}
}
