package sqlite

import (
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestLearnedAtIsWhenTheLastDirectionEnteredReview(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t)
	start := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

	// answer moves one card to state at time at, storing the answer as the scheduler would.
	cards := map[string]study.Progress{}
	answer := func(key, direction string, state fsrs.State, at time.Time) {
		t.Helper()
		id := key + "/" + direction
		prev, seen := cards[id]
		if !seen {
			prev = study.Progress{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: key, Direction: direction}
		}
		next := prev
		next.State, next.LastSeen, next.DueAt = state, at, at
		if err := s.RecordAnswerOnce(ctx, prev, next, state != fsrs.Relearning, study.InputChoice, !seen, "", ""); err != nil {
			t.Fatal(err)
		}
		cards[id] = next
	}

	answer("食べる", "kanji_to_reading", fsrs.Learning, start)
	answer("食べる", "kanji_to_reading", fsrs.Review, start.Add(time.Hour))
	answer("食べる", "reading_to_meaning", fsrs.Review, start.Add(2*time.Hour))

	answer("飲む", "kanji_to_reading", fsrs.Review, start)
	answer("飲む", "reading_to_meaning", fsrs.Learning, start.Add(time.Hour))

	answer("見る", "kanji_to_reading", fsrs.Review, start)
	answer("見る", "kanji_to_reading", fsrs.Relearning, start.Add(24*time.Hour))
	answer("見る", "kanji_to_reading", fsrs.Review, start.Add(25*time.Hour))

	// An answer saved before answers recorded their state hides when its card entered review.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO answer_history(user_id,item_kind,item_key,direction,answered_at,correct,input_mode,is_new) VALUES(1,'vocab','行く','kanji_to_reading',?,1,0,1)`, formatTime(start)); err != nil {
		t.Fatal(err)
	}
	cards["行く/kanji_to_reading"] = study.Progress{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "行く", Direction: "kanji_to_reading", State: fsrs.Learning, LastSeen: start, DueAt: start}
	if err := s.Upsert(ctx, cards["行く/kanji_to_reading"]); err != nil {
		t.Fatal(err)
	}
	answer("行く", "kanji_to_reading", fsrs.Review, start.Add(time.Hour))

	got, err := s.LearnedAt(ctx, 1, domain.ItemVocab)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]time.Time{
		"食べる": start.Add(2 * time.Hour),
		"見る":  start.Add(25 * time.Hour),
	}
	if len(got) != len(want) {
		t.Fatalf("LearnedAt = %v, want %v", got, want)
	}
	for key, at := range want {
		if !got[key].Equal(at) {
			t.Errorf("LearnedAt[%s] = %v, want %v", key, got[key], at)
		}
	}

	if other, err := s.LearnedAt(ctx, 2, domain.ItemVocab); err != nil || len(other) != 0 {
		t.Errorf("LearnedAt for another user = %v, %v; want none", other, err)
	}
}
