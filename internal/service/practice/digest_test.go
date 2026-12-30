package practice

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

var (
	digestWords = []domain.Word{
		{Kanji: "食べる", Kana: "たべる", English: "to eat"},
		{Kanji: "ありがとう", Kana: "ありがとう", English: "thank you"},
		{Kanji: "水", Kana: "みず", English: "water"},
	}
	digestKana = domain.Kana{Hiragana: "あ", Katakana: "ア"}
)

func describeDigestKana(kind study.ItemKind, key string) (string, bool) {
	if kind != domain.ItemKana || key != digestKana.ItemKey() {
		return "", false
	}
	return digestKana.Hiragana + "・" + digestKana.Katakana, true
}

func row(kind study.ItemKind, key, direction string, state fsrs.State, seen time.Time, correct, wrong int) study.Progress {
	return study.Progress{
		UserID:     1,
		ItemKind:   kind,
		ItemKey:    key,
		Direction:  direction,
		State:      state,
		Stability:  5,
		Difficulty: 5,
		DueAt:      seen.Add(24 * time.Hour),
		Correct:    correct,
		Wrong:      wrong,
		LastSeen:   seen,
	}
}

func TestDigestTodayCutoffIsLocalMidnight(t *testing.T) {
	taipei := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 11, 2, 23, 30, 0, 0, taipei)
	repo := &testutil.StubProgressRepository{}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), digestWords, describeDigestKana, nil)

	got, err := d.Today(context.Background(), 1, now, nil)
	if err != nil {
		t.Fatalf("Today failed: %v", err)
	}

	want := time.Date(2026, 11, 2, 0, 0, 0, 0, taipei)
	if len(repo.TouchedSinceCalls) != 1 || !repo.TouchedSinceCalls[0].Equal(want) {
		t.Errorf("TouchedSince cutoffs = %v, want [%v]", repo.TouchedSinceCalls, want)
	}
	if got.Day != "2026-11-02" {
		t.Errorf("Day = %q, want 2026-11-02", got.Day)
	}
}

func TestDigestTodayItems(t *testing.T) {
	now := time.Date(2026, 11, 2, 23, 0, 0, 0, time.UTC)
	eat := digestWords[0].ItemKey()
	thanks := digestWords[1].ItemKey()

	tests := []struct {
		name  string
		rows  []study.Progress
		marks map[string]string
		check func(t *testing.T, got Digest)
	}{
		{
			name: "directions of one item merge into summed counts and any learning direction flags it",
			rows: []study.Progress{
				row(domain.ItemVocab, eat, "kanji_to_reading", fsrs.Review, now, 3, 1),
				row(domain.ItemVocab, eat, "reading_to_meaning", fsrs.Relearning, now, 2, 2),
			},
			check: func(t *testing.T, got Digest) {
				if len(got.Items) != 1 {
					t.Fatalf("Items = %+v, want one merged item", got.Items)
				}
				it := got.Items[0]
				if it.Correct != 5 || it.Wrong != 3 {
					t.Errorf("Correct/Wrong = %d/%d, want 5/3", it.Correct, it.Wrong)
				}
				if !it.Learning {
					t.Error("Learning = false, want true while one direction is relearning")
				}
			},
		},
		{
			name: "learning items sort ahead of reviewed ones and the weak mark carries over",
			rows: []study.Progress{
				row(domain.ItemVocab, thanks, "kanji_to_reading", fsrs.Review, now, 4, 9),
				row(domain.ItemVocab, eat, "kanji_to_reading", fsrs.Learning, now, 1, 0),
			},
			marks: map[string]string{eat: domain.MarkWeak},
			check: func(t *testing.T, got Digest) {
				if len(got.Items) != 2 || got.Items[0].Text != "食べる（たべる）" {
					t.Fatalf("Items = %+v, want the learning 食べる first despite fewer misses", got.Items)
				}
				if !got.Items[0].Weak || got.Items[1].Weak {
					t.Errorf("Weak flags = %v/%v, want true/false", got.Items[0].Weak, got.Items[1].Weak)
				}
			},
		},
		{
			name: "display text per kind",
			rows: []study.Progress{
				row(domain.ItemKana, "あ", "", fsrs.Review, now, 1, 0),
				row(domain.ItemVocab, thanks, "kanji_to_reading", fsrs.Review, now, 1, 0),
				row(domain.ItemCloze, eat, "", fsrs.Review, now, 1, 0),
			},
			check: func(t *testing.T, got Digest) {
				texts := map[study.ItemKind]string{}
				meanings := map[study.ItemKind]string{}
				for _, it := range got.Items {
					texts[it.Kind] = it.Text
					meanings[it.Kind] = it.Meaning
				}
				if texts[domain.ItemKana] != "あ・ア" || meanings[domain.ItemKana] != "" {
					t.Errorf("kana = %q/%q, want あ・ア and no meaning", texts[domain.ItemKana], meanings[domain.ItemKana])
				}
				if texts[domain.ItemVocab] != "ありがとう" || meanings[domain.ItemVocab] != "thank you" {
					t.Errorf("kana-only word = %q/%q, want ありがとう / thank you", texts[domain.ItemVocab], meanings[domain.ItemVocab])
				}
				if texts[domain.ItemCloze] != "食べる（たべる）" {
					t.Errorf("cloze text = %q, want its source word", texts[domain.ItemCloze])
				}
			},
		},
		{
			name: "keys no catalog resolves are skipped",
			rows: []study.Progress{
				row(domain.ItemVocab, "gone\tgone", "kanji_to_reading", fsrs.Review, now, 1, 0),
				row(domain.ItemKana, "zz", "", fsrs.Review, now, 1, 0),
			},
			check: func(t *testing.T, got Digest) {
				if len(got.Items) != 0 {
					t.Errorf("Items = %+v, want none", got.Items)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.StubProgressRepository{Touched: tt.rows, Marks: tt.marks}
			d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), digestWords, describeDigestKana, nil)
			got, err := d.Today(context.Background(), 1, now, nil)
			if err != nil {
				t.Fatalf("Today failed: %v", err)
			}
			tt.check(t, got)
		})
	}
}

func TestDigestUsesTodaysAnswerHistoryCounts(t *testing.T) {
	now := time.Date(2026, 11, 2, 23, 0, 0, 0, time.UTC)
	eat := digestWords[0].ItemKey()
	repo := &testutil.StubProgressRepository{
		Touched: []study.Progress{row(domain.ItemVocab, eat, "kanji_to_reading", fsrs.Review, now, 9, 4)},
		Answers: []study.AnswerRecord{
			{ItemKind: domain.ItemVocab, ItemKey: eat, Direction: "kanji_to_reading", AnsweredAt: now, Correct: false},
			{ItemKind: domain.ItemVocab, ItemKey: eat, Direction: "kanji_to_reading", AnsweredAt: now, Correct: true},
			{ItemKind: domain.ItemVocab, ItemKey: eat, Direction: "kanji_to_reading", AnsweredAt: now, Correct: true},
		},
	}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), digestWords, describeDigestKana, nil)

	got, err := d.Today(context.Background(), 1, now, nil)
	if err != nil {
		t.Fatalf("Today failed: %v", err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("Items = %+v, want one item", got.Items)
	}
	if got.Items[0].Correct != 2 || got.Items[0].Wrong != 1 {
		t.Errorf("today's Correct/Wrong = %d/%d, want 2/1 (not lifetime 9/4)", got.Items[0].Correct, got.Items[0].Wrong)
	}
}

func TestDigestTodayCapsItems(t *testing.T) {
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	total := maxDigestItems + 5
	words := make([]domain.Word, total)
	rows := make([]study.Progress, total)
	for i := range words {
		words[i] = domain.Word{Kanji: fmt.Sprintf("語%d", i), Kana: fmt.Sprintf("ご%d", i)}
		rows[i] = row(domain.ItemVocab, words[i].ItemKey(), "kanji_to_reading", fsrs.Review, now, 1, 0)
	}
	d := NewDigester(NewScheduler(&testutil.StubProgressRepository{Touched: rows}, drill.CoursePolicy()), words, nil, nil)

	got, err := d.Today(context.Background(), 1, now, nil)
	if err != nil {
		t.Fatalf("Today failed: %v", err)
	}
	if len(got.Items) != maxDigestItems || got.Omitted != 5 {
		t.Errorf("len(Items)=%d Omitted=%d, want %d and 5", len(got.Items), got.Omitted, maxDigestItems)
	}
}

func TestDigestTodayTotalsDue(t *testing.T) {
	d := NewDigester(NewScheduler(&testutil.StubProgressRepository{}, drill.CoursePolicy()), digestWords, describeDigestKana, nil)

	due := map[study.ItemKind]int{domain.ItemKana: 2, domain.ItemVocab: 5, domain.ItemShadow: 3}
	got, err := d.Today(context.Background(), 1, time.Now(), due)
	if err != nil {
		t.Fatalf("Today failed: %v", err)
	}
	if got.Due != 7 || got.ShadowDue != 3 {
		t.Errorf("Due = %d, ShadowDue = %d, want 7 and 3", got.Due, got.ShadowDue)
	}
}

func TestDigestTodayRepoErrorPropagates(t *testing.T) {
	repo := &testutil.StubProgressRepository{TouchedErr: errors.New("boom")}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), digestWords, describeDigestKana, nil)
	if _, err := d.Today(context.Background(), 1, time.Now(), nil); err == nil {
		t.Error("Today: want error propagated from repo.TouchedSince")
	}
}

func TestDigestTodayNilSchedulerIsEmpty(t *testing.T) {
	d := NewDigester(nil, digestWords, describeDigestKana, nil)
	got, err := d.Today(context.Background(), 1, time.Now(), nil)
	if err != nil {
		t.Fatalf("Today failed: %v", err)
	}
	if len(got.Items) != 0 || got.Due != 0 || got.Streak != 0 {
		t.Errorf("Today on nil scheduler = %+v, want empty digest", got)
	}
}
