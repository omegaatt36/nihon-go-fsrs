package sqlite

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestDailyPlanAllowsFirstWordWithDefaults(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, "first", time.Now())
	if err != nil || !ok {
		t.Fatalf("first word: allowed=%v, error=%v", ok, err)
	}
}

func TestDailyPlanDefaultTimezoneAndSavedZone(t *testing.T) {
	local := time.Local
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	time.Local = tokyo
	t.Cleanup(func() { time.Local = local })
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 1, 1, 15, 30, 0, 0, time.UTC)
	if ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, "word", now); err != nil || !ok {
		t.Fatalf("introduce word: allowed=%v, err=%v", ok, err)
	}
	plan, err := s.DailyPlan(ctx, 1, now)
	if err != nil || plan.Timezone != "Asia/Tokyo" || plan.Introduced != 1 || plan.Saved {
		t.Fatalf("default plan = %+v, err=%v", plan, err)
	}
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 5, Timezone: "America/New_York"}); err != nil {
		t.Fatal(err)
	}
	plan, err = s.DailyPlan(ctx, 1, now)
	if err != nil || plan.Timezone != "America/New_York" || plan.Introduced != 0 || !plan.Saved {
		t.Fatalf("saved plan = %+v, err=%v", plan, err)
	}
}

func TestSaveDailyPlanRejectsUnknownTimezone(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, zone := range []string{"", "Local", "+8", "Mars/Olympus"} {
		if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 5, Timezone: zone}); err == nil {
			t.Errorf("SaveDailyPlan accepted timezone %q", zone)
		}
	}
}

func TestInitializeDailyPlanOnlyInserts(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.InitializeDailyPlan(ctx, 1, "America/Chicago"); err != nil {
		t.Fatal(err)
	}
	if err := s.InitializeDailyPlan(ctx, 1, "Europe/London"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	got, err := s.DailyPlan(ctx, 1, now)
	want := study.DailyPlan{NewLimit: 5, Timezone: "America/Chicago", Saved: true}
	if err != nil || got != want {
		t.Fatalf("initialized plan = %+v, err=%v, want %+v", got, err, want)
	}
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 9, Timezone: "Asia/Tokyo"}); err != nil {
		t.Fatal(err)
	}
	if err := s.InitializeDailyPlan(ctx, 1, "Europe/London"); err != nil {
		t.Fatal(err)
	}
	got, err = s.DailyPlan(ctx, 1, now)
	want = study.DailyPlan{NewLimit: 9, Timezone: "Asia/Tokyo", Saved: true}
	if err != nil || got != want {
		t.Fatalf("manually updated plan = %+v, err=%v, want %+v", got, err, want)
	}
}

func TestDailyPlanReservations(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 1, 1, 16, 30, 0, 0, time.UTC)
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 1, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	errs := make(chan error, 2)
	for _, key := range []string{"a", "b"} {
		wg.Go(func() {
			ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, key, now)
			results <- ok
			errs <- err
		})
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for ok := range results {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("reserved %d words, want 1", count)
	}
	p, err := s.DailyPlan(ctx, 1, now)
	if err != nil || p.Introduced != 1 {
		t.Fatalf("plan: %+v, %v", p, err)
	}
	ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, "c", now.Add(24*time.Hour))
	if err != nil || !ok {
		t.Fatalf("new day: %v %v", ok, err)
	}
}

func TestIntroducedToday(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 5, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	midnight := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	for _, item := range []struct {
		user int64
		kind study.ItemKind
		key  string
		at   time.Time
	}{
		{1, domain.ItemVocab, "yesterday", midnight.Add(-time.Minute)},
		{1, domain.ItemVocab, "today", midnight},
		{1, domain.ItemKana, "あ", midnight},
		{2, domain.ItemVocab, "theirs", midnight},
	} {
		if ok, err := s.IntroduceItem(ctx, item.user, item.kind, item.key, item.at); err != nil || !ok {
			t.Fatalf("introduce %s: allowed=%v, err=%v", item.key, ok, err)
		}
	}
	keys, err := s.IntroducedToday(ctx, 1, domain.ItemVocab, midnight.Add(time.Hour))
	if _, ok := keys["today"]; err != nil || !ok || len(keys) != 1 {
		t.Errorf("IntroducedToday = %v, %v, want {today}", keys, err)
	}
}

func TestGuestPurgeDailyPlan(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	if err = s.SaveDailyPlan(ctx, -1, study.DailyPlan{NewLimit: 2, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.IntroduceItem(ctx, -1, domain.ItemVocab, "word", now); err != nil {
		t.Fatal(err)
	}
	if err = s.AllowMoreToday(ctx, -1, 5, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.IntroduceItem(ctx, -1, domain.ItemVocab, "second", now); err != nil {
		t.Fatal(err)
	}
	if err = s.AllowMoreToday(ctx, -1, 5, now); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteGuestProgressBefore(ctx, now); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM daily_plan_settings)+(SELECT count(*) FROM daily_plan_introductions)+(SELECT count(*) FROM daily_plan_extras)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining: %d, %v", count, err)
	}
}

func TestAllowMoreToday(t *testing.T) {
	const more = 5
	now := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		limit    int
		met      int
		asks     int
		then     int
		at       time.Time
		wantPlan study.DailyPlan
		wantLeft int
	}{
		{"opens more once the limit is reached", 2, 2, 1, -1, now, study.DailyPlan{NewLimit: 2, ExtraToday: 5, Introduced: 2}, 5},
		{"does nothing while today has room", 2, 1, 1, -1, now, study.DailyPlan{NewLimit: 2, Introduced: 1}, 1},
		{"a repeated request adds nothing", 2, 2, 2, -1, now, study.DailyPlan{NewLimit: 2, ExtraToday: 5, Introduced: 2}, 5},
		{"a paused plan opens too", 0, 0, 1, -1, now, study.DailyPlan{ExtraToday: 5}, 5},
		{"tomorrow starts from the saved limit", 2, 2, 1, -1, now.Add(24 * time.Hour), study.DailyPlan{NewLimit: 2}, 2},
		{"the day ends in the learner's zone", 2, 2, 1, -1, now.Add(12 * time.Hour), study.DailyPlan{NewLimit: 2, ExtraToday: 5, Introduced: 2}, 5},
		{"and not later", 2, 2, 1, -1, now.Add(13 * time.Hour), study.DailyPlan{NewLimit: 2}, 2},
		{"a raised limit keeps the extra items", 2, 2, 1, 4, now, study.DailyPlan{NewLimit: 4, ExtraToday: 5, Introduced: 2}, 7},
		{"a lowered limit still counts", 2, 2, 1, 0, now, study.DailyPlan{ExtraToday: 5, Introduced: 2}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			s, err := Open(ctx, ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			save := func(limit int) {
				t.Helper()
				if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: limit, Timezone: "Asia/Taipei"}); err != nil {
					t.Fatal(err)
				}
			}
			save(tt.limit)
			for i := range tt.met {
				if ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, fmt.Sprint("met", i), now); err != nil || !ok {
					t.Fatalf("IntroduceItem = %v, %v, want true", ok, err)
				}
			}
			for range tt.asks {
				if err := s.AllowMoreToday(ctx, 1, more, now); err != nil {
					t.Fatalf("AllowMoreToday: %v", err)
				}
			}
			if tt.then >= 0 {
				save(tt.then)
			}

			tt.wantPlan.Timezone, tt.wantPlan.Saved = "Asia/Taipei", true
			if got, err := s.DailyPlan(ctx, 1, tt.at); err != nil || got != tt.wantPlan {
				t.Errorf("DailyPlan = %+v, %v, want %+v", got, err, tt.wantPlan)
			}
			left := 0
			for ; left < 20; left++ {
				ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, fmt.Sprint("new", left), tt.at)
				if err != nil {
					t.Fatal(err)
				}
				if !ok {
					break
				}
			}
			if left != tt.wantLeft {
				t.Errorf("%d more items could start, want %d", left, tt.wantLeft)
			}
		})
	}
}

func TestAllowMoreTodayAgain(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	fill := func() int {
		t.Helper()
		for i := range 50 {
			ok, err := s.IntroduceItem(ctx, 1, domain.ItemVocab, fmt.Sprint(t.Name(), i), now)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				return i
			}
		}
		t.Fatal("the limit never stopped new items")
		return 0
	}
	if got := fill(); got != 5 {
		t.Fatalf("default day brought in %d, want 5", got)
	}
	if err := s.AllowMoreToday(ctx, 1, 5, now); err != nil {
		t.Fatal(err)
	}
	if got := fill(); got != 10 {
		t.Fatalf("after asking once %d, want 10", got)
	}
	if plan, err := s.DailyPlan(ctx, 1, now); err != nil || plan.Saved {
		t.Errorf("DailyPlan = %+v, %v; asking for more must not save the default settings", plan, err)
	}
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 1, Timezone: domain.DefaultTimezone()}); err != nil {
		t.Fatal(err)
	}
	if err := s.AllowMoreToday(ctx, 1, 5, now); err != nil {
		t.Fatal(err)
	}
	if got := fill(); got != 15 {
		t.Errorf("after lowering the limit and asking again %d, want 15", got)
	}
}

func TestDailyPlanCapSharedAcrossKindsAndLoweredByDue(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 2, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		kind study.ItemKind
		key  string
		want bool
	}{
		{domain.ItemKana, "あ", true},
		{domain.ItemCloze, "s1", true},
		{domain.ItemParticle, "s1", false},
		{domain.ItemKana, "あ", true},
	} {
		if ok, err := s.IntroduceItem(ctx, 1, step.kind, step.key, now); err != nil || ok != step.want {
			t.Fatalf("IntroduceItem(%s, %s) = %v, %v, want %v", step.kind, step.key, ok, err, step.want)
		}
	}
	keys, err := s.IntroducedKeys(ctx, 1, domain.ItemKana)
	if _, ok := keys["あ"]; err != nil || !ok || len(keys) != 1 {
		t.Fatalf("IntroducedKeys(kana) = %v, %v, want {あ}", keys, err)
	}

	for i := range 200 {
		if err := s.Upsert(ctx, study.Progress{UserID: 2, ItemKind: domain.ItemVocab, ItemKey: fmt.Sprint(i), Direction: "kanji_to_reading", DueAt: now.Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := s.DailyPlan(ctx, 2, now)
	if err != nil || plan.NewLimit != 5 {
		t.Fatalf("DailyPlan = %+v, %v, want NewLimit=5", plan, err)
	}
	if ok, err := s.IntroduceItem(ctx, 2, domain.ItemVocab, "new", now); err != nil || !ok {
		t.Fatalf("IntroduceItem with a 200-item backlog = %v, %v, want true", ok, err)
	}
}
