package jpcourse

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

var goldenWords = map[string]bool{
	"とも": true, "ともだち": true, "電車": true, "電車賃": true, "たまご": true, "たまごやき": true,
	"きっぷ": true, "きっぷうりば": true, "としょかん": true, "こちらこそ": true, "まち": true, "にぎやか": true, "お菓子": true,
}

func TestInspectOrderChunksGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/order_chunks.tsv")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) < 50 {
		t.Fatalf("golden file has %d sentences", len(lines))
	}
	for _, want := range lines {
		ja, _, _ := strings.Cut(want, "\t")
		chunks, ok, reason := InspectOrderChunks(ja, goldenWords)
		if got := strings.Join([]string{ja, strconv.FormatBool(ok), strings.Join(chunks, "|"), reason}, "\t"); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

func BenchmarkInspectOrderChunks(b *testing.B) {
	words := map[string]bool{}
	for i := range 1500 {
		words["駅"+strconv.Itoa(i)] = true
	}
	for b.Loop() {
		InspectOrderChunks("私は駅で切符を買います。", words)
	}
}
