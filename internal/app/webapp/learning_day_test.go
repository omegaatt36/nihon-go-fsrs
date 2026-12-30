package webapp

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestLearningDay(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	ctx := t.Context()
	now := time.Date(2026, 1, 1, 0, 5, 0, 0, time.FixedZone("local", 8*3600))
	req := authenticatedTestRequest(http.MethodGet, "/ui/api/home", nil)
	feed, err := reading.New().Load(ctx, "n5")
	if err != nil {
		t.Fatal(err)
	}
	a := feed.Articles[1]
	record := func(i int, at time.Time) {
		t.Helper()
		if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemShadow, "repeat", shadowKey(a, i), false, study.InputSpoken, at, study.AnswerAttempt{Picked: "again"}); err != nil {
			t.Fatal(err)
		}
	}
	record(2, now.Add(-time.Hour))
	record(1, now.Add(-time.Minute))
	record(1, now)
	day := h.learningDay(req, 0, study.DailyPlan{}, now)
	if day.Shadowed != 1 || day.Drills != 0 || day.Mission != "" || day.Article != a.ID || len(day.Sentences) != 2 || day.Sentences[0] != 2 || day.Sentences[1] == 1 {
		t.Fatalf("day: %+v", day)
	}
	record(0, now)
	record(2, now)
	if day := h.learningDay(req, 0, study.DailyPlan{}, now); day.Shadowed != 3 || day.Article != "" {
		t.Fatalf("finished: %+v", day)
	}
}

func TestHomeOffersDailyReading(t *testing.T) {
	h := newTestHandlerWithDB(t)
	day := getHome(t, h).Day
	if day == nil || day.Article == "" {
		t.Fatalf("missing plan: %+v", day)
	}
	data := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=n5&shadow=daily", nil)).Data
	if data.Article == nil || data.Article.ID != day.Article || len(data.DailyShadow) != 3 {
		t.Fatalf("unexpected daily queue: %v", data.DailyShadow)
	}
}

func TestHomeCountsShadowingApartFromReviews(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	feed, err := reading.New().Load(t.Context(), "n5")
	if err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().Add(-24 * time.Hour)
	if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemShadow, "repeat", shadowKey(feed.Articles[0], 0), false, study.InputSpoken, yesterday, study.AnswerAttempt{Picked: "again"}); err != nil {
		t.Fatal(err)
	}
	home := getHome(t, h)
	if home.TotalDue.Count != 0 || home.DueAvailable {
		t.Errorf("home review due = %+v available %v, want 0 without a review entry", home.TotalDue, home.DueAvailable)
	}
	if home.Day == nil || home.Day.ShadowDue != 1 {
		t.Fatalf("home day = %+v, want one due shadow sentence", home.Day)
	}
}

func TestLearningDaySeparatesDrillsAndMission(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	h.ai = testAI(t, newFakeGemini(t, http.StatusOK, `{}`), newFakeAIUsage(), nil)
	h.liveSessions = store
	h.missions = store
	ctx := t.Context()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	req := authenticatedTestRequest(http.MethodGet, "/ui/api/home", nil)
	if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemKana, "forward", "あ", true, study.InputChoice, now); err != nil {
		t.Fatal(err)
	}
	if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemVocab, "listening", "test", true, study.InputSpoken, now); err != nil {
		t.Fatal(err)
	}
	id, err := store.StartLiveSession(ctx, 0, now, "test", live.MissionPrefix+"train")
	if err != nil {
		t.Fatal(err)
	}
	if day := h.learningDay(req, 0, study.DailyPlan{}, now); day.Drills != 1 || day.Mission == "" || day.Spoke {
		t.Fatalf("before exchange: %+v", day)
	}
	turns := []live.Turn{{Role: "user", Text: "こんにちは"}, {Role: "model", Text: "こんにちは"}}
	if _, err := store.SaveLiveTranscript(ctx, 0, id, turns); err != nil {
		t.Fatal(err)
	}
	if day := h.learningDay(req, 0, study.DailyPlan{}, now); !day.Spoke {
		t.Fatalf("missing exchange: %+v", day)
	}
	if day := h.learningDay(req, 0, study.DailyPlan{}, now.AddDate(0, 0, 1)); day.Spoke || day.Drills != 0 {
		t.Fatalf("stale goals: %+v", day)
	}
}

func TestLearningDayLogsUnreadableHistory(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	logs := captureLogsWebapp(t)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	req := authenticatedTestRequest(http.MethodGet, "/ui/api/home", nil)
	if day := h.learningDay(req, 0, study.DailyPlan{}, time.Now()); day != nil {
		t.Fatalf("day = %+v, want nil without answer history", day)
	}
	if !strings.Contains(logs.String(), "failed to load today's answers") {
		t.Fatalf("logs = %q, want the read error", logs.String())
	}
}

func TestDrillPace(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		seconds []int
		want    int
	}{
		{"no history", nil, 0},
		{"too few gaps", []int{0, 5, 10, 15}, 0},
		{"even median", []int{0, 3, 9, 19, 31}, 8},
		{"ignore breaks and duplicates", []int{0, 8, 8, 16, 500, 508, 516, 570}, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var answers []study.AnswerRecord
			for _, sec := range tc.seconds {
				answers = append(answers, study.AnswerRecord{ItemKind: domain.ItemKana, AnsweredAt: start.Add(time.Duration(sec) * time.Second)})
			}
			if got := drillPace(answers); got != tc.want {
				t.Fatalf("pace = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDrillPaceExcludesSpeaking(t *testing.T) {
	for _, interruption := range []study.AnswerRecord{
		{ItemKind: domain.ItemShadow},
		{InputMode: study.InputSpoken},
	} {
		answers := make([]study.AnswerRecord, 6)
		answers[2] = interruption
		for i := range answers {
			answers[i].AnsweredAt = time.Unix(int64(i*5), 0)
		}
		if got := drillPace(answers); got != 0 {
			t.Fatalf("pace = %d after interruption %+v", got, interruption)
		}
	}
}
