package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestMarkUpsertOverwriteAndUnmark(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if err := s.Mark(ctx, 42, "水\tみず", domain.MarkKnown); err != nil {
		t.Fatalf("Mark known failed: %v", err)
	}
	marks, err := s.MarksFor(ctx, 42)
	if err != nil {
		t.Fatalf("MarksFor failed: %v", err)
	}
	if got := marks["水\tみず"]; got != domain.MarkKnown {
		t.Fatalf("MarksFor after Mark = %q, want %q", got, domain.MarkKnown)
	}

	// Overwriting the same item_key must replace the mark, not error.
	if err := s.Mark(ctx, 42, "水\tみず", domain.MarkWeak); err != nil {
		t.Fatalf("Mark overwrite failed: %v", err)
	}
	marks, err = s.MarksFor(ctx, 42)
	if err != nil {
		t.Fatalf("MarksFor after overwrite failed: %v", err)
	}
	if got := marks["水\tみず"]; got != domain.MarkWeak {
		t.Fatalf("MarksFor after overwrite = %q, want %q", got, domain.MarkWeak)
	}

	if err := s.Unmark(ctx, 42, "水\tみず"); err != nil {
		t.Fatalf("Unmark failed: %v", err)
	}
	if marks, err = s.MarksFor(ctx, 42); err != nil {
		t.Fatalf("MarksFor after Unmark failed: %v", err)
	}
	if len(marks) != 0 {
		t.Fatalf("MarksFor after Unmark = %v, want empty", marks)
	}

	// Unmarking an absent mark is a no-op, not an error.
	if err := s.Unmark(ctx, 42, "水\tみず"); err != nil {
		t.Fatalf("Unmark on absent row failed: %v", err)
	}
}

func TestMarksForScopedToUser(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if err := s.Mark(ctx, 1, "あ", domain.MarkKnown); err != nil {
		t.Fatalf("Mark user 1 failed: %v", err)
	}
	if err := s.Mark(ctx, 2, "い", domain.MarkWeak); err != nil {
		t.Fatalf("Mark user 2 failed: %v", err)
	}

	for _, tc := range []struct {
		userID int64
		want   map[string]string
	}{
		{1, map[string]string{"あ": domain.MarkKnown}},
		{2, map[string]string{"い": domain.MarkWeak}},
		{3, map[string]string{}},
	} {
		got, err := s.MarksFor(ctx, tc.userID)
		if err != nil {
			t.Fatalf("MarksFor(%d) failed: %v", tc.userID, err)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("MarksFor(%d) = %v, want %v", tc.userID, got, tc.want)
		}
		for k, v := range tc.want {
			if got[k] != v {
				t.Errorf("MarksFor(%d)[%q] = %q, want %q", tc.userID, k, got[k], v)
			}
		}
	}
}

func TestGuestPurgeDeletesOrphanedGuestMarks(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	stale := now.Add(-8 * 24 * time.Hour)
	fresh := now.Add(-6 * 24 * time.Hour)

	// -1 goes fully stale, so its marks must go with its progress; -2 keeps
	// fresh progress, so its marks survive; 42 is a real user and is never
	// touched, even with stale progress.
	if err := s.Upsert(ctx, study.Progress{UserID: -1, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "", DueAt: now, LastSeen: stale}); err != nil {
		t.Fatalf("upsert guest -1 failed: %v", err)
	}
	if err := s.Upsert(ctx, study.Progress{UserID: -2, ItemKind: domain.ItemKana, ItemKey: "い", Direction: "", DueAt: now, LastSeen: fresh}); err != nil {
		t.Fatalf("upsert guest -2 failed: %v", err)
	}
	if err := s.Upsert(ctx, study.Progress{UserID: 42, ItemKind: domain.ItemKana, ItemKey: "う", Direction: "", DueAt: now, LastSeen: stale}); err != nil {
		t.Fatalf("upsert user 42 failed: %v", err)
	}
	for _, tc := range []struct {
		userID  int64
		itemKey string
	}{
		{-1, "あ"}, {-2, "い"}, {42, "う"},
	} {
		if err := s.Mark(ctx, tc.userID, tc.itemKey, domain.MarkKnown); err != nil {
			t.Fatalf("Mark(%d, %q) failed: %v", tc.userID, tc.itemKey, err)
		}
	}

	if err := s.DeleteGuestProgressBefore(ctx, now.Add(-7*24*time.Hour)); err != nil {
		t.Fatalf("DeleteGuestProgressBefore failed: %v", err)
	}

	if marks, err := s.MarksFor(ctx, -1); err != nil {
		t.Fatalf("MarksFor(-1) failed: %v", err)
	} else if len(marks) != 0 {
		t.Errorf("guest -1 marks = %v, want empty after purge", marks)
	}
	if marks, err := s.MarksFor(ctx, -2); err != nil {
		t.Fatalf("MarksFor(-2) failed: %v", err)
	} else if marks["い"] != domain.MarkKnown {
		t.Errorf("guest -2 marks = %v, want い kept (fresh progress survived)", marks)
	}
	if marks, err := s.MarksFor(ctx, 42); err != nil {
		t.Fatalf("MarksFor(42) failed: %v", err)
	} else if marks["う"] != domain.MarkKnown {
		t.Errorf("user 42 marks = %v, want う kept (positive user never purged)", marks)
	}
}

func TestApplyMarkWithResetsBothLand(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	resets := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "kanji_to_kana", DueAt: now, LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "kana_to_kanji", DueAt: now, LastSeen: now},
	}
	if err := s.ApplyMarkWithResets(ctx, 1, "水\tみず", domain.MarkWeak, resets); err != nil {
		t.Fatalf("ApplyMarkWithResets failed: %v", err)
	}

	marks, err := s.MarksFor(ctx, 1)
	if err != nil {
		t.Fatalf("MarksFor failed: %v", err)
	}
	if marks["水\tみず"] != domain.MarkWeak {
		t.Fatalf("mark after apply = %q, want %q", marks["水\tみず"], domain.MarkWeak)
	}
	for _, want := range resets {
		got, ok, err := s.Get(ctx, want.UserID, want.ItemKind, want.Direction, want.ItemKey)
		if err != nil || !ok {
			t.Fatalf("reset %s: ok=%v err=%v", want.Direction, ok, err)
		}
		if got.State != fsrs.New || !got.DueAt.Equal(want.DueAt) {
			t.Errorf("reset %s: state = %v due = %v, want New due %v", want.Direction, got.State, got.DueAt, want.DueAt)
		}
	}
}

func TestApplyMarkWithResetsNormalizesResetUserIDs(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	// Both resets carry a wrong UserID (2); the method must write them
	// under the intended user 1 regardless.
	resets := []study.Progress{
		{UserID: 2, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "kanji_to_kana", DueAt: now, LastSeen: now},
		{UserID: 2, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "kana_to_kanji", DueAt: now, LastSeen: now},
	}
	if err := s.ApplyMarkWithResets(ctx, 1, "水\tみず", domain.MarkWeak, resets); err != nil {
		t.Fatalf("ApplyMarkWithResets failed: %v", err)
	}

	for _, want := range resets {
		if _, ok, err := s.Get(ctx, 2, want.ItemKind, want.Direction, want.ItemKey); err != nil {
			t.Fatalf("Get user 2 %s failed: %v", want.Direction, err)
		} else if ok {
			t.Errorf("reset %s landed under user 2; UserID not normalized", want.Direction)
		}
		got, ok, err := s.Get(ctx, 1, want.ItemKind, want.Direction, want.ItemKey)
		if err != nil || !ok {
			t.Fatalf("Get user 1 %s: ok=%v err=%v", want.Direction, ok, err)
		}
		if got.UserID != 1 {
			t.Errorf("reset %s persisted with user_id = %d, want 1", want.Direction, got.UserID)
		}
	}
}

func TestApplyMarkWithResetsRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER fail_second_reset
		BEFORE INSERT ON progress WHEN NEW.direction = 'boom' BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatalf("create test trigger failed: %v", err)
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	resets := []study.Progress{
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "fine", DueAt: now, LastSeen: now},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", Direction: "boom", DueAt: now, LastSeen: now},
	}
	if err := s.ApplyMarkWithResets(ctx, 1, "水\tみず", domain.MarkWeak, resets); err == nil {
		t.Fatal("ApplyMarkWithResets with failing reset succeeded, want error")
	}

	marks, err := s.MarksFor(ctx, 1)
	if err != nil {
		t.Fatalf("MarksFor after rollback failed: %v", err)
	}
	if _, marked := marks["水\tみず"]; marked {
		t.Error("mark survived after failed apply; transaction did not roll back")
	}
	for _, want := range resets {
		if _, ok, err := s.Get(ctx, want.UserID, want.ItemKind, want.Direction, want.ItemKey); err != nil {
			t.Fatalf("Get after rollback failed: %v", err)
		} else if ok {
			t.Errorf("reset %s survived after failed apply; transaction did not roll back", want.Direction)
		}
	}
}
