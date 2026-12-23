package domain

import (
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func TestValidMark(t *testing.T) {
	tests := []struct {
		mark string
		want bool
	}{
		{MarkKnown, true},
		{MarkWeak, true},
		{MarkNext, true},
		{"", false},
		{"Known", false},
		{"forgotten", false},
	}
	for _, tt := range tests {
		if got := ValidMark(tt.mark); got != tt.want {
			t.Errorf("ValidMark(%q) = %v, want %v", tt.mark, got, tt.want)
		}
	}
}

// A known mark pulls the item from vocab selection only; every other kind
// keeps practicing it.
func TestKnownExcludes(t *testing.T) {
	tests := []struct {
		kind study.ItemKind
		want bool
	}{
		{ItemVocab, true},
		{ItemKana, false},
		{ItemVerb, false},
	}
	for _, tt := range tests {
		if got := KnownExcludes(tt.kind); got != tt.want {
			t.Errorf("KnownExcludes(%q) = %v, want %v", tt.kind, got, tt.want)
		}
	}
}

// The weak factor must lift an item above unmarked peers regardless of the
// base weight, and leave unmarked weights untouched.
func TestSelectionWeight(t *testing.T) {
	tests := []struct {
		base float64
		mark string
		want float64
	}{
		{1, "", 1},
		{2.5, MarkKnown, 2.5},
		{1, MarkWeak, WeakWeightFactor},
		{2.5, MarkWeak, 2.5 * WeakWeightFactor},
	}
	for _, tt := range tests {
		if got := SelectionWeight(tt.base, tt.mark); got != tt.want {
			t.Errorf("SelectionWeight(%v, %q) = %v, want %v", tt.base, tt.mark, got, tt.want)
		}
	}
}

// A weak mark resets every vocab direction of the item to a New card due
// immediately, while keeping the answer counts of each row.
func TestWeakResets(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	current := []study.Progress{
		{UserID: 7, ItemKind: ItemVocab, ItemKey: "w1", Direction: "jp->en", State: fsrs.Review, Stability: 30, Difficulty: 5, DueAt: now.Add(24 * time.Hour), Correct: 9, Wrong: 2, LastSeen: now.Add(-time.Hour)},
		{UserID: 7, ItemKind: ItemVocab, ItemKey: "w1", Direction: "en->jp", State: fsrs.Learning, Stability: 1, Difficulty: 6, RemainingSteps: 1, DueAt: now.Add(time.Hour), Correct: 3, Wrong: 1, LastSeen: now.Add(-2 * time.Hour)},
		{UserID: 7, ItemKind: ItemVocab, ItemKey: "w2", Direction: "jp->en", State: fsrs.Review, Stability: 10, Difficulty: 5, Correct: 5, Wrong: 0},
		{UserID: 7, ItemKind: ItemKana, ItemKey: "w1", Direction: "recog", State: fsrs.Review, Stability: 4, Difficulty: 5, Correct: 4, Wrong: 0},
		{UserID: 8, ItemKind: ItemVocab, ItemKey: "w1", Direction: "jp->en", State: fsrs.Review, Stability: 2, Difficulty: 5, Correct: 2, Wrong: 0},
	}
	got := WeakResets(current, 7, "w1", now)
	if len(got) != 2 {
		t.Fatalf("WeakResets returned %d rows, want 2 (only w1's vocab directions)", len(got))
	}
	wantDirs := map[string]struct{ correct, wrong int }{
		"jp->en": {9, 2},
		"en->jp": {3, 1},
	}
	for _, p := range got {
		want, ok := wantDirs[p.Direction]
		if !ok {
			t.Fatalf("unexpected reset direction %q", p.Direction)
		}
		if p.State != fsrs.New || p.Stability != 0 || p.Difficulty != 0 || p.RemainingSteps != 0 {
			t.Errorf("%s: memory = (%v, %v, %v, %d), want a zeroed New card", p.Direction, p.State, p.Stability, p.Difficulty, p.RemainingSteps)
		}
		if !p.DueAt.Equal(now) {
			t.Errorf("%s: DueAt = %v, want due immediately %v", p.Direction, p.DueAt, now)
		}
		if p.Correct != want.correct || p.Wrong != want.wrong {
			t.Errorf("%s: counts = (%d, %d), want preserved (%d, %d)", p.Direction, p.Correct, p.Wrong, want.correct, want.wrong)
		}
		if p.UserID != 7 {
			t.Errorf("%s: UserID = %d, want 7", p.Direction, p.UserID)
		}
		if !p.LastSeen.Equal(currentByDirection(current, p.Direction).LastSeen) {
			t.Errorf("%s: LastSeen changed", p.Direction)
		}
		delete(wantDirs, p.Direction)
	}
	if len(wantDirs) != 0 {
		t.Errorf("missing reset directions: %v", wantDirs)
	}
}

// An item with no stored vocab rows produces no resets — nothing to reset.
func TestWeakResetsNoRows(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if got := WeakResets(nil, 7, "w1", now); len(got) != 0 {
		t.Errorf("WeakResets(nil) = %v, want no rows", got)
	}
	got := WeakResets([]study.Progress{{ItemKind: ItemVocab, ItemKey: "w2"}}, 7, "w1", now)
	if len(got) != 0 {
		t.Errorf("WeakResets(other item) = %v, want no rows", got)
	}
}

// Unmarking is a pure no-op: the helpers never mutate the rows they are
// given, so a caller passing its stored rows keeps them intact.
func TestWeakResetsDoesNotMutateInput(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rows := []study.Progress{{UserID: 7, ItemKind: ItemVocab, ItemKey: "w1", Direction: "jp->en", State: fsrs.Review, Stability: 10, Difficulty: 5, Correct: 5, Wrong: 1, LastSeen: now.Add(-time.Hour)}}
	before := rows[0]
	_ = WeakResets(rows, 7, "w1", now)
	if rows[0] != before {
		t.Errorf("WeakResets mutated its input: got %+v, want %+v", rows[0], before)
	}
}

func currentByDirection(rows []study.Progress, direction string) study.Progress {
	for _, p := range rows {
		if p.Direction == direction {
			return p
		}
	}
	return study.Progress{}
}
