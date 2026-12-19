package practice

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestWordPickerReturnsOriginalPoolIndex(t *testing.T) {
	known := domain.Word{Kanji: "known", Kana: "shared"}
	target := domain.Word{Kanji: "target", Kana: "shared"}
	repo := &stubProgressRepository{marks: map[string]string{known.ItemKey(): domain.MarkKnown}}
	pick := NewScheduler(repo).WordPicker(t.Context(), 1, domain.WordReadingMeaning, time.Now())
	for _, tc := range []struct {
		name string
		pool []domain.Word
		want int
	}{
		{"first matching key after filtering", []domain.Word{known, target, target}, 1},
		{"reordered pool", []domain.Word{target, known}, 0},
		{"all known", []domain.Word{known}, -1},
		{"empty", nil, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pick(tc.pool); got != tc.want {
				t.Fatalf("pick = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestKanaPickerPreservesTeachingOrder(t *testing.T) {
	repo := &stubProgressRepository{}
	pick := NewScheduler(repo).KanaPicker(t.Context(), 1, domain.DirectionForward, time.Now())
	pool := []domain.Kana{{Hiragana: "zulu"}, {Hiragana: "alpha"}}
	if got := pick(pool); got != 0 || !slices.Equal(repo.introducedCalls, []string{"zulu"}) {
		t.Fatalf("pick = %d, introduced = %v, want 0 and [zulu]", got, repo.introducedCalls)
	}
	if got := pick([]domain.Kana{{}}); got != -1 {
		t.Fatalf("empty key returned index %d, want -1", got)
	}
}

type spellingItem string

func (i spellingItem) ItemKey() string { return string(i) }

func TestPoolPickerWithSpellingItems(t *testing.T) {
	repo := &stubProgressRepository{}
	pick := poolPicker[spellingItem](t.Context(), NewScheduler(repo), 1, "spelling", "dictation", time.Now())
	if got := pick([]spellingItem{"harbor"}); got != 0 || !slices.Equal(repo.introducedCalls, []string{"harbor"}) {
		t.Fatalf("pick = %d, introduced = %v, want 0 and [harbor]", got, repo.introducedCalls)
	}
}
