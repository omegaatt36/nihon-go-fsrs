package practice

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func pickIndex[T any](t *testing.T, pick func([]T) (int, error), pool []T) int {
	t.Helper()
	i, err := pick(pool)
	if err != nil {
		t.Fatal(err)
	}
	return i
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
	repo := &testutil.StubProgressRepository{}
	pick := PoolPicker[spellingItem](t.Context(), NewScheduler(repo, CoursePolicy()), 1, "spelling", "dictation", time.Now())
	if got := pickIndex(t, pick, []spellingItem{"harbor"}); got != 0 || !slices.Equal(repo.IntroducedCalls, []string{"harbor"}) {
		t.Fatalf("pick = %d, introduced = %v, want 0 and [harbor]", got, repo.IntroducedCalls)
	}
}

func TestPickersReturnReadErrors(t *testing.T) {
	want := errors.New("boom")
	s := NewScheduler(&testutil.StubProgressRepository{SeenErr: want}, CoursePolicy())
	pool := []spellingItem{"harbor", "island"}
	pick := PoolPicker[spellingItem](t.Context(), s, 1, "spelling", "dictation", time.Now())
	if i, err := pick(pool); i != -1 || !errors.Is(err, want) {
		t.Errorf("pick = (%d, %v), want -1 and the store's error", i, err)
	}
	scoped := ScopedPick(func(i spellingItem) bool { return i == "island" }, pick)
	if i, err := scoped(pool); i != -1 || !errors.Is(err, want) {
		t.Errorf("scoped pick = (%d, %v), want -1 and the store's error", i, err)
	}
}

func TestScopedPickMapsBackToThePool(t *testing.T) {
	pool := []string{"a", "b", "c", "d"}
	first := func(p []string) (int, error) { return 0, nil }
	if got := pickIndex(t, ScopedPick(func(s string) bool { return s == "c" || s == "d" }, first), pool); got != 2 {
		t.Errorf("scoped pick = %d, want 2, the first kept item's index in the pool", got)
	}
	if got := pickIndex(t, ScopedPick(func(string) bool { return false }, first), pool); got != 0 {
		t.Errorf("scoped pick = %d, want the whole pool when nothing is kept", got)
	}
	if got := pickIndex(t, ScopedPick(func(string) bool { return true }, func([]string) (int, error) { return -1, nil }), pool); got != -1 {
		t.Errorf("scoped pick = %d, want -1 when the picker finds nothing", got)
	}
}
