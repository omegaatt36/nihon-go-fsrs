package jpquiz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice/practicetest"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func nextKey(t *testing.T, s *practice.Scheduler, kind study.ItemKind, direction string, keys []string, now time.Time) string {
	t.Helper()
	key, err := s.NextKey(t.Context(), 1, kind, direction, keys, now)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestRecordAnswerVocabListeningUsesOwnDirection(t *testing.T) {
	repo := &practicetest.StubProgressRepository{GetOK: false}
	s := practice.NewScheduler(repo, Policy())
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemVocab, "listening", "水\tみず", true, study.InputChoice, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.Upserted) != 1 {
		t.Fatalf("Upsert called %d times, want 1", len(repo.Upserted))
	}
	got := repo.Upserted[0]
	if got.ItemKind != domain.ItemVocab {
		t.Errorf("upserted ItemKind = %q, want vocab", got.ItemKind)
	}
	if got.Direction != "listening" {
		t.Errorf("upserted Direction = %q, want %q (listening's own row, separate from the other three vocab directions)", got.Direction, "listening")
	}
	if got.ItemKey != "水\tみず" {
		t.Errorf("upserted ItemKey = %q, want %q", got.ItemKey, "水\tみず")
	}
}

func TestRecordAnswerVocabListeningAdvances(t *testing.T) {
	repo := &practicetest.StubProgressRepository{GetOK: false}
	s := practice.NewScheduler(repo, Policy())
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemVocab, "listening", "水\tみず", true, study.InputChoice, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if got := repo.Upserted[0]; got.State != fsrs.Learning || got.Correct != 1 {
		t.Errorf("upserted = %+v, want State=Learning Correct=1 (new item, advanced once)", got)
	}
}

func TestNextKeyRollsOutListeningToWordAFewADay(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, taipei)
	listening := string(domain.WordListeningWord)
	started := func(n int, dir string) []study.AnswerRecord {
		out := make([]study.AnswerRecord, n)
		for i := range out {
			out[i] = study.AnswerRecord{ItemKind: domain.ItemVocab, ItemKey: fmt.Sprintf("w%d", i), Direction: dir, AnsweredAt: now, IsNew: true}
		}
		return out
	}
	tests := []struct {
		name      string
		answers   []study.AnswerRecord
		direction string
		want      string
	}{
		{"a met word starts while today's starts last", started(9, listening), listening, "met"},
		{"spent starts leave only a slotted new word", started(10, listening), listening, ""},
		{"other directions do not spend the starts", started(10, string(domain.WordKanjiReading)), listening, "met"},
		{"kanji to reading never rolls out", started(10, string(domain.WordKanjiReading)), string(domain.WordKanjiReading), "met"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &practicetest.StubProgressRepository{NoSlots: true, Introduced: map[string]struct{}{"met": {}}, Answers: tt.answers, Plan: study.DailyPlan{Timezone: "Asia/Taipei"}}
			if got := nextKey(t, practice.NewScheduler(repo, Policy()), domain.ItemVocab, tt.direction, []string{"met", "unmet"}, now); got != tt.want {
				t.Errorf("NextKey = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNextKeyIntroducesRealKanaInTableOrder(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pool := NewQuiz(domain.All).PoolKeys(domain.SetAll)
	repo := &practicetest.StubProgressRepository{}
	s := practice.NewScheduler(repo, Policy())
	got := make([]string, 0, len(pool))
	for range pool {
		key := nextKey(t, s, domain.ItemKana, "forward", pool, now)
		if key == "" {
			t.Fatalf("NextKey stopped after %d kana", len(got))
		}
		got = append(got, key)
		pool = slices.DeleteFunc(pool, func(k string) bool { return k == key })
	}
	var want []string
	for _, k := range domain.All {
		want = append(want, k.ItemKey())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("introduction order = %v, want the kana table order", got[:min(len(got), 10)])
	}
	if got[0] != "あ" || got[len(domain.Gojuon)] != domain.Dakuon[0].ItemKey() || got[len(got)-1] != domain.Gaikoku[len(domain.Gaikoku)-1].ItemKey() {
		t.Errorf("first, first dakuon and last = %s, %s, %s", got[0], got[len(domain.Gojuon)], got[len(got)-1])
	}

	met := &practicetest.StubProgressRepository{NoSlots: true, Introduced: map[string]struct{}{"う": {}, "い": {}}}
	if got := nextKey(t, practice.NewScheduler(met, Policy()), domain.ItemKana, "forward", []string{"あ", "い", "う"}, now); got != "い" {
		t.Errorf("kana met elsewhere = %q, want い, the first of them in table order", got)
	}
}

func TestNextKeyVocabExcludesKnownMark(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{
		DueRows: []study.Progress{{ItemKey: "known-key"}},
		Seen:    map[string]struct{}{"known-key": {}},
		Marks:   map[string]string{"known-key": domain.MarkKnown},
	}
	s := practice.NewScheduler(repo, Policy(), study.WithRand(rand.New(rand.NewPCG(3, 4))))
	pool := []string{"known-key", "other"}

	for range 500 {
		if got := nextKey(t, s, domain.ItemVocab, "recognition", pool, now); got == "known-key" {
			t.Fatal("NextKey returned known-marked vocab key from some bucket")
		}
	}
}

func TestNextKeyVocabAllKnownReturnsEmpty(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{Marks: map[string]string{"a": domain.MarkKnown, "b": domain.MarkKnown}}
	s := practice.NewScheduler(repo, Policy(), study.WithRand(rand.New(rand.NewPCG(3, 4))))

	if got := nextKey(t, s, domain.ItemVocab, "recognition", []string{"a", "b"}, now); got != "" {
		t.Errorf("NextKey(all known) = %q, want empty string", got)
	}
}

func TestNextKeyKanaNotExcludedByKnownMark(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{Marks: map[string]string{"あ": domain.MarkKnown}}
	s := practice.NewScheduler(repo, Policy(), study.WithRand(rand.New(rand.NewPCG(3, 4))))

	if got := nextKey(t, s, domain.ItemKana, "forward", []string{"あ"}, now); got != "あ" {
		t.Errorf("NextKey(kana, known-marked key) = %q, want あ (marks only exclude vocab)", got)
	}
}

func TestNextKeyWeakPrioritizedOverDuePeers(t *testing.T) {
	repo := &practicetest.StubProgressRepository{
		DueRows: []study.Progress{
			{ItemKey: "plain"},
			{ItemKey: "hard"},
		},
		Marks:   map[string]string{"hard": domain.MarkWeak},
		NoSlots: true,
	}
	s := practice.NewScheduler(repo, Policy(), study.WithRand(rand.New(rand.NewPCG(5, 6))))

	plain, hard := 0, 0
	for range 1000 {
		switch nextKey(t, s, domain.ItemVocab, "recognition", []string{"plain", "hard"}, time.Now()) {
		case "plain":
			plain++
		case "hard":
			hard++
		default:
			t.Fatal("NextKey picked nothing, want a due word")
		}
	}
	if hard <= plain {
		t.Errorf("weak item picked %d times vs plain %d, want weak prioritized", hard, plain)
	}
}

func TestNextDueExcludesKnownVocabRow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{
		DueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "known-key", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now.Add(time.Hour)},
		},
		Marks: map[string]string{"known-key": domain.MarkKnown},
	}
	s := practice.NewScheduler(repo, Policy())

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NextDue ok = false, want true")
	}
	want := practice.DueItem{Kind: domain.ItemKana, Direction: "forward", ItemKey: "あ"}
	if got != want {
		t.Errorf("NextDue = %+v, want %+v (known vocab row skipped)", got, want)
	}
}

func TestNextDueWeakVocabKeepsNormalOrdering(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{
		DueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "hard-key", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now.Add(time.Hour)},
		},
		Marks: map[string]string{"hard-key": domain.MarkWeak},
	}
	s := practice.NewScheduler(repo, Policy())

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NextDue ok = false, want true")
	}
	want := practice.DueItem{Kind: domain.ItemVocab, Direction: "recognition", ItemKey: "hard-key"}
	if got != want {
		t.Errorf("NextDue = %+v, want %+v (weak row keeps head position)", got, want)
	}
}

func TestNextDueKnownMarkDoesNotAffectKanaRow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{
		DueAcross: []study.Progress{
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now},
		},
		Marks: map[string]string{"あ": domain.MarkKnown},
	}
	s := practice.NewScheduler(repo, Policy())

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got.ItemKey != "あ" {
		t.Errorf("NextDue = (%+v, %v), want the kana row (marks only exclude vocab)", got, ok)
	}
}

func TestRecordAnswerMarkedVocabStillRecords(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{GetOK: false, Marks: map[string]string{"水\tみず": domain.MarkKnown}}
	s := practice.NewScheduler(repo, Policy())

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemVocab, "recognition", "水\tみず", true, study.InputChoice, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.Upserted) != 1 {
		t.Fatalf("Upsert called %d times, want 1", len(repo.Upserted))
	}
	if got := repo.Upserted[0]; got.State != fsrs.Learning || got.ItemKey != "水\tみず" {
		t.Errorf("upserted = %+v, want normal advance (State=Learning) despite known mark", got)
	}
}

func TestNextKeyVocabMarksErrorDegradesToUnfiltered(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &practicetest.StubProgressRepository{
		DueRows:  []study.Progress{{ItemKey: "a"}},
		Seen:     map[string]struct{}{"a": {}},
		MarksErr: errors.New("boom"),
	}
	s := practice.NewScheduler(repo, Policy(), study.WithRand(rand.New(rand.NewPCG(3, 4))))
	pool := []string{"a", "b"}

	sawB := false
	for range 500 {
		got := nextKey(t, s, domain.ItemVocab, "recognition", pool, now)
		if got != "a" && got != "b" {
			t.Fatalf("NextKey returned unexpected key %q", got)
		}
		if got == "b" {
			sawB = true
		}
	}
	if !sawB {
		t.Error("new bucket never reached with marks lookup failing")
	}
}

func TestNextDueWhereFetchesMarksOnce(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, repo := range map[string]*practicetest.StubProgressRepository{
		"nil marks": {DueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "a", DueAt: now},
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "b", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now},
		}},
		"marks error": {DueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "a", DueAt: now},
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "b", DueAt: now},
		}, MarksErr: errors.New("boom")},
	} {
		t.Run(name, func(t *testing.T) {
			s := practice.NewScheduler(repo, Policy())
			if _, ok, err := s.NextDueWhere(context.Background(), 1, now, func(practice.DueItem) (bool, error) { return true, nil }); err != nil || !ok {
				t.Fatalf("NextDueWhere = (ok=%v, err=%v), want (true, nil)", ok, err)
			}
			if repo.MarksCalls != 1 {
				t.Errorf("MarksFor called %d times, want exactly 1 per NextDueWhere call", repo.MarksCalls)
			}
		})
	}
}

func TestVocabFilterDropsKnownKeepsWeakAndUnmarked(t *testing.T) {
	repo := &practicetest.StubProgressRepository{Marks: map[string]string{
		"水\tみず": domain.MarkKnown,
		"火\tひ":  domain.MarkWeak,
	}}
	s := practice.NewScheduler(repo, Policy())

	filter := VocabFilter(context.Background(), s, 1)
	if filter == nil {
		t.Fatal("VocabFilter = nil, want a filter")
	}
	got := filter(wordPool)
	if len(got) != len(wordPool)-1 {
		t.Fatalf("filter kept %d of %d words, want %d", len(got), len(wordPool), len(wordPool)-1)
	}
	for _, w := range got {
		if w.ItemKey() == "水\tみず" {
			t.Errorf("filter kept known-marked word %+v", w)
		}
	}
}

func TestVocabFilterWithoutAStoreKeepsEveryWord(t *testing.T) {
	pool := testutil.Words()
	for name, s := range map[string]*practice.Scheduler{"nil scheduler": nil, "no store": practice.NewScheduler(nil, Policy())} {
		if got := VocabFilter(t.Context(), s, 1)(pool); len(got) != len(pool) {
			t.Errorf("%s: kept %d of %d words, want all", name, len(got), len(pool))
		}
	}
}

func TestVocabFilterMarksErrorDegradesToUnfiltered(t *testing.T) {
	repo := &practicetest.StubProgressRepository{MarksErr: errors.New("boom")}
	s := practice.NewScheduler(repo, Policy())
	logs := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := VocabFilter(context.Background(), s, 1)(wordPool)
	if len(got) != len(wordPool) {
		t.Errorf("filter kept %d of %d words on marks error, want all", len(got), len(wordPool))
	}
	if !strings.Contains(logs.String(), "failed to load word marks") || !strings.Contains(logs.String(), "boom") {
		t.Errorf("logs = %q, want the marks error", logs.String())
	}
}

func TestVocabFilterFetchesMarksOnce(t *testing.T) {
	repo := &practicetest.StubProgressRepository{}
	s := practice.NewScheduler(repo, Policy())

	VocabFilter(context.Background(), s, 1)(wordPool)
	if repo.MarksCalls != 1 {
		t.Errorf("MarksFor called %d times, want exactly 1 per VocabFilter call", repo.MarksCalls)
	}
}

func TestRecordAnswerShadowUsesSelfRating(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	due := map[string]time.Time{}
	for _, rating := range []string{"hard", "good"} {
		repo := &practicetest.StubProgressRepository{GetOK: false}
		attempt := study.AnswerAttempt{Picked: rating}
		if err := practice.NewScheduler(repo, Policy()).RecordAnswer(t.Context(), 7, domain.ItemShadow, "repeat", "n5:a:0", true, study.InputSpoken, now, attempt); err != nil {
			t.Fatalf("RecordAnswer(%q): %v", rating, err)
		}
		if len(repo.Upserted) != 1 {
			t.Fatalf("%q upserts = %d, want 1", rating, len(repo.Upserted))
		}
		want, err := study.AdvanceShadow(study.Progress{UserID: 7, ItemKind: domain.ItemShadow, ItemKey: "n5:a:0", Direction: "repeat"}, rating, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := repo.Upserted[0]; got != want {
			t.Errorf("%q upserted %+v, want %+v", rating, got, want)
		}
		due[rating] = repo.Upserted[0].DueAt
	}
	if !due["hard"].Before(due["good"]) {
		t.Errorf("hard due %v, good due %v, want hard sooner", due["hard"], due["good"])
	}
}

func TestRecordAnswerShadowRejectsMissingRating(t *testing.T) {
	repo := &practicetest.StubProgressRepository{GetOK: false}
	err := practice.NewScheduler(repo, Policy()).RecordAnswer(t.Context(), 7, domain.ItemShadow, "repeat", "n5:a:0", true, study.InputSpoken, time.Now())
	if err == nil || len(repo.Upserted) != 0 {
		t.Errorf("RecordAnswer without a rating = %v with %d upserts, want an error and no write", err, len(repo.Upserted))
	}
}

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
	repo := &practicetest.StubProgressRepository{Marks: map[string]string{known.ItemKey(): domain.MarkKnown}}
	pick := WordPicker(t.Context(), practice.NewScheduler(repo, Policy()), 1, domain.WordReadingMeaning, time.Now())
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
	repo := &practicetest.StubProgressRepository{}
	pick := KanaPicker(t.Context(), practice.NewScheduler(repo, Policy()), 1, domain.ModeHiragana, domain.DirectionForward, time.Now())
	pool := []domain.Kana{{Hiragana: "zulu"}, {Hiragana: "alpha"}}
	if got := pickIndex(t, pick, pool); got != 0 || !slices.Equal(repo.IntroducedCalls, []string{"zulu"}) {
		t.Fatalf("pick = %d, introduced = %v, want 0 and [zulu]", got, repo.IntroducedCalls)
	}
	if got := pickIndex(t, pick, []domain.Kana{{}}); got != -1 {
		t.Fatalf("empty key returned index %d, want -1", got)
	}
}

func TestPlannedQuestionsReturnPickErrors(t *testing.T) {
	want := errors.New("boom")
	s := practice.NewScheduler(&practicetest.StubProgressRepository{SeenErr: want}, Policy())
	ctx, now := t.Context(), time.Now()
	words := NewWordQuiz(testutil.Words())
	byShape := func(d domain.WordDirection) drill.PickFunc[domain.Word] { return WordPicker(ctx, s, 1, d, now) }
	tests := []struct {
		name     string
		generate func() (bool, error)
	}{
		{"kana", func() (bool, error) {
			_, ok, err := NewQuiz(domain.All).GeneratePlanned(domain.ModeHiragana, domain.DirectionForward, domain.SetAll, KanaPicker(ctx, s, 1, domain.ModeHiragana, domain.DirectionForward, now))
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
			_, ok, err := NewVerbQuiz(testutil.Words()).GeneratePlanned(domain.FormTe, domain.SetAllWords, VerbPicker(ctx, s, 1, domain.FormTe, now))
			return ok, err
		}},
		{"adjective", func() (bool, error) {
			_, ok, err := NewAdjectiveQuiz(testutil.Words()).GeneratePlanned(domain.AdjTe, domain.SetAllWords, AdjectivePicker(ctx, s, 1, domain.AdjTe, now))
			return ok, err
		}},
		{"particle", func() (bool, error) {
			_, ok, err := NewParticleQuiz(testutil.Particles(), testutil.Words()).GeneratePlanned(domain.SetAllWords, ParticlePicker(ctx, s, 1, now))
			return ok, err
		}},
		{"cloze", func() (bool, error) {
			_, ok, err := NewClozeQuiz(testutil.Cloze(), testutil.Words()).GeneratePlanned(domain.SetAllWords, ClozePicker(ctx, s, 1, now))
			return ok, err
		}},
		{"counter", func() (bool, error) {
			_, ok, err := GenerateCounter(domain.CounterAllGroups, CounterPicker(ctx, s, 1, now))
			return ok, err
		}},
		{"onyomi", func() (bool, error) {
			_, ok, err := GenerateOnyomi(OnyomiPicker(ctx, s, 1, now), nil)
			return ok, err
		}},
		{"kanji", func() (bool, error) {
			_, ok, err := NewKanjiQuiz(kanjiFixture()).Generate(domain.KanjiRead, domain.SetAllWords, KanjiPicker(ctx, s, 1, domain.KanjiRead, now))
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
