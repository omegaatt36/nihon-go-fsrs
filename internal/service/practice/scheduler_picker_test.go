package practice

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// pickIndex runs pick over pool and fails the test when it cannot choose.
func pickIndex[T any](t *testing.T, pick func([]T) (int, error), pool []T) int {
	t.Helper()
	i, err := pick(pool)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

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
			if got := pickIndex(t, pick, tc.pool); got != tc.want {
				t.Fatalf("pick = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestKanaPickerPreservesTeachingOrder(t *testing.T) {
	repo := &stubProgressRepository{}
	pick := NewScheduler(repo).KanaPicker(t.Context(), 1, domain.DirectionForward, time.Now())
	pool := []domain.Kana{{Hiragana: "zulu"}, {Hiragana: "alpha"}}
	if got := pickIndex(t, pick, pool); got != 0 || !slices.Equal(repo.introducedCalls, []string{"zulu"}) {
		t.Fatalf("pick = %d, introduced = %v, want 0 and [zulu]", got, repo.introducedCalls)
	}
	if got := pickIndex(t, pick, []domain.Kana{{}}); got != -1 {
		t.Fatalf("empty key returned index %d, want -1", got)
	}
}

type spellingItem string

func (i spellingItem) ItemKey() string { return string(i) }

func TestFocusFindsTheKey(t *testing.T) {
	pool := []spellingItem{"harbor", "island"}
	for key, want := range map[string]int{"island": 1, "river": -1} {
		if got := pickIndex(t, Focus[spellingItem](key), pool); got != want {
			t.Errorf("Focus(%q) = %d, want %d", key, got, want)
		}
	}
}

func TestPoolPickerWithSpellingItems(t *testing.T) {
	repo := &stubProgressRepository{}
	pick := poolPicker[spellingItem](t.Context(), NewScheduler(repo), 1, "spelling", "dictation", time.Now())
	if got := pickIndex(t, pick, []spellingItem{"harbor"}); got != 0 || !slices.Equal(repo.introducedCalls, []string{"harbor"}) {
		t.Fatalf("pick = %d, introduced = %v, want 0 and [harbor]", got, repo.introducedCalls)
	}
}

func TestPickersReturnReadErrors(t *testing.T) {
	want := errors.New("boom")
	s := NewScheduler(&stubProgressRepository{seenErr: want})
	pool := []spellingItem{"harbor", "island"}
	pick := poolPicker[spellingItem](t.Context(), s, 1, "spelling", "dictation", time.Now())
	if i, err := pick(pool); i != -1 || !errors.Is(err, want) {
		t.Errorf("pick = (%d, %v), want -1 and the store's error", i, err)
	}
	scoped := ScopedPick(func(i spellingItem) bool { return i == "island" }, pick)
	if i, err := scoped(pool); i != -1 || !errors.Is(err, want) {
		t.Errorf("scoped pick = (%d, %v), want -1 and the store's error", i, err)
	}
}

// Every engine that asks the scheduler must tell a failed read apart from a
// pool with nothing left to ask.
func TestPlannedQuestionsReturnPickErrors(t *testing.T) {
	want := errors.New("boom")
	s := NewScheduler(&stubProgressRepository{seenErr: want})
	ctx, now := t.Context(), time.Now()
	words := NewWordQuiz(testutil.Words())
	byShape := func(d domain.WordDirection) PickFunc[domain.Word] { return s.WordPicker(ctx, 1, d, now) }
	tests := []struct {
		name     string
		generate func() (bool, error)
	}{
		{"kana", func() (bool, error) {
			_, ok, err := NewQuiz(domain.All).GeneratePlanned(domain.ModeHiragana, domain.DirectionForward, domain.SetAll, s.KanaPicker(ctx, 1, domain.DirectionForward, now))
			return ok, err
		}},
		{"word", func() (bool, error) {
			_, ok, err := words.GeneratePlanned(domain.WordReadingMeaning, domain.SetAllWords, nil, byShape(domain.WordReadingMeaning))
			return ok, err
		}},
		{"word by shape", func() (bool, error) {
			_, ok, err := words.GenerateByShape(domain.WordByShape, domain.SetAllWords, nil, nil, byShape)
			return ok, err
		}},
		{"verb", func() (bool, error) {
			_, ok, err := NewVerbQuiz(testutil.Words()).GeneratePlanned(domain.FormTe, domain.SetAllWords, s.VerbPicker(ctx, 1, domain.FormTe, now))
			return ok, err
		}},
		{"adjective", func() (bool, error) {
			_, ok, err := NewAdjectiveQuiz(testutil.Words()).GeneratePlanned(domain.AdjTe, domain.SetAllWords, s.AdjectivePicker(ctx, 1, domain.AdjTe, now))
			return ok, err
		}},
		{"particle", func() (bool, error) {
			_, ok, err := NewParticleQuiz(testutil.Particles(), testutil.Words()).GeneratePlanned(domain.SetAllWords, s.ParticlePicker(ctx, 1, now))
			return ok, err
		}},
		{"cloze", func() (bool, error) {
			_, ok, err := NewClozeQuiz(testutil.Cloze(), testutil.Words()).GeneratePlanned(domain.SetAllWords, s.ClozePicker(ctx, 1, now))
			return ok, err
		}},
		{"counter", func() (bool, error) {
			_, ok, err := GenerateCounter(domain.CounterAllGroups, s.CounterPicker(ctx, 1, now))
			return ok, err
		}},
		{"onyomi", func() (bool, error) {
			_, ok, err := GenerateOnyomi(s.OnyomiPicker(ctx, 1, now), nil)
			return ok, err
		}},
		{"kanji", func() (bool, error) {
			_, ok, err := NewKanjiQuiz(kanjiFixture()).Generate(domain.KanjiRead, domain.SetAllWords, s.KanjiPicker(ctx, 1, domain.KanjiRead, now))
			return ok, err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if ok, err := tt.generate(); ok || !errors.Is(err, want) {
				t.Errorf("generate = (%v, %v), want no question and the store's error", ok, err)
			}
		})
	}
}
