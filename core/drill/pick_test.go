package drill

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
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

type stubProgress struct {
	nextErr    error
	learned    map[string]struct{}
	learnedErr error
}

func (s *stubProgress) NextKey(_ context.Context, _ int64, _ study.ItemKind, _ string, keys []string, _ time.Time) (string, error) {
	if s.nextErr != nil || len(keys) == 0 {
		return "", s.nextErr
	}
	return keys[len(keys)-1], nil
}

func (s *stubProgress) LearnedKeysIn(context.Context, int64, study.ItemKind, string) (map[string]struct{}, error) {
	return s.learned, s.learnedErr
}

func TestPoolPickerFindsTheScheduledKey(t *testing.T) {
	pick := PoolPicker[spellingItem](t.Context(), &stubProgress{}, 1, "spelling", "dictation", time.Now())
	if got := pickIndex(t, pick, []spellingItem{"harbor", "island"}); got != 1 {
		t.Errorf("pick = %d, want 1, the key the scheduler chose", got)
	}
	if got := pickIndex(t, pick, nil); got != -1 {
		t.Errorf("pick from an empty pool = %d, want -1", got)
	}
}

func TestPickersReturnReadErrors(t *testing.T) {
	want := errors.New("boom")
	s := &stubProgress{nextErr: want}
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
