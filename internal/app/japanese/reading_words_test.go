package japanese

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestReadingWordsSkipsAmbiguousKana(t *testing.T) {
	index := newReadingCatalogIndex(testutil.Words())
	cases := []struct {
		lemma reading.Lemma
		want  int
	}{
		{reading.Lemma{Surface: "わかる", Base: "わかる"}, 1},
		{reading.Lemma{Surface: "かく", Base: "かく"}, 0},
		{reading.Lemma{Surface: "ぜんぜん", Base: "ぜんぜん"}, 1},
		{reading.Lemma{Surface: "ＸＹＺ", Base: "ＸＹＺ"}, 0},
		{reading.Lemma{Surface: "新聞", Base: "新聞", Reading: "しんぶん"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.lemma.Base, func(t *testing.T) {
			if got := index.matches(tc.lemma); len(got) != tc.want {
				t.Fatalf("matches(%q) = %+v, want %d entries", tc.lemma.Base, got, tc.want)
			}
		})
	}
}
