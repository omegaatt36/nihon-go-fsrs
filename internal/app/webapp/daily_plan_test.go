package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func postDailyPlan(t *testing.T, h *Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := authenticatedTestRequest(http.MethodPost, "/ui/daily-plan", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.handleDailyPlanSave(rec, req)
	return rec
}

func TestDailyPlanSaveStoresTimezone(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)

	rec := postDailyPlan(t, h, url.Values{"new_limit": {"7"}, "timezone": {"Asia/Tokyo"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
	}
	plan, _, err := h.scheduler.DailyPlan(t.Context(), 0, time.Now())
	if err != nil {
		t.Fatalf("DailyPlan: %v", err)
	}
	if plan.NewLimit != 7 || plan.Timezone != "Asia/Tokyo" {
		t.Errorf("saved plan = %+v", plan)
	}
	if got := decodeEnvelope[homeView](t, rec).Data.Plan.Timezone; got != "Asia/Tokyo" {
		t.Errorf("home re-render shows zone %q, want the saved Asia/Tokyo", got)
	}
}

func TestDailyPlanSaveRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
	}{
		{"unknown zone", url.Values{"new_limit": {"5"}, "timezone": {"Mars/Olympus"}}},
		{"legacy offset in place of a zone", url.Values{"new_limit": {"5"}, "timezone": {"480"}}},
		{"missing zone", url.Values{"new_limit": {"5"}}},
		{"limit out of range", url.Values{"new_limit": {"101"}, "timezone": {"UTC"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			if rec := postDailyPlan(t, h, tt.form); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
		})
	}
}

// With today's slots spent, a drill serves only what the learner has met before,
// and says so when that is nothing, instead of slipping in a random new item.
func TestQuizHonorsSpentDailyPlan(t *testing.T) {
	for _, target := range []string{
		"/ui/api/quiz?kind=kana",
		"/ui/api/quiz?kind=vocab",
		"/ui/api/quiz?kind=verb",
		"/ui/api/quiz?kind=adjective",
		"/ui/api/quiz?kind=particle",
		"/ui/api/quiz?kind=cloze",
	} {
		t.Run(target, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 0, Timezone: "UTC"}); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			h.handleQuiz(rec, authenticatedTestRequest(http.MethodGet, target, nil))
			body := decodeEnvelope[planUnavailableView](t, rec)
			if body.View != "plan_unavailable" {
				t.Errorf("view = %q, want plan_unavailable", body.View)
			}
			if want := (planUnavailableView{More: moreNewItems, Paused: true}); body.Data != want {
				t.Errorf("data = %+v, want %+v", body.Data, want)
			}
		})
	}
}

func TestQuizServesSeenItemWhenDailyPlanSpent(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	ctx := t.Context()
	if err := h.scheduler.SaveDailyPlan(ctx, 0, study.DailyPlan{NewLimit: 0, Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	if err := h.scheduler.RecordAnswer(ctx, 0, domain.ItemKana, "forward", "あ", true, study.InputChoice, time.Now()); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		rec := httptest.NewRecorder()
		h.handleQuiz(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?kind=kana&set=seion", nil))
		var body struct {
			View string
			Data struct{ Hiragana string }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.View != "quiz" || body.Data.Hiragana != "あ" {
			t.Fatalf("got view %q item %q, want quiz on あ", body.View, body.Data.Hiragana)
		}
	}
}

// Asking for more opens the drill the limit stopped and leaves the saved limit
// as it was. The home page counts the extra items, but still estimates the days
// left from the saved limit.
func TestLearnMoreToday(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	ctx := t.Context()
	if err := h.scheduler.SaveDailyPlan(ctx, 0, study.DailyPlan{NewLimit: 1, Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	quiz := func(kind string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.handleQuiz(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?kind="+kind, nil))
		return decodeEnvelope[json.RawMessage](t, rec).View
	}
	home := func(method string, handle http.HandlerFunc) homeView {
		t.Helper()
		rec := httptest.NewRecorder()
		handle(rec, authenticatedTestRequest(method, "/ui/api/home", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		return decodeEnvelope[homeView](t, rec).Data
	}

	if got := home(http.MethodGet, h.handleHome).MoreNewItems; got != 0 {
		t.Errorf("home offers %d more before the limit is reached, want 0", got)
	}
	if got := quiz("kana"); got != "quiz" {
		t.Fatalf("view = %q, want the day's one new item", got)
	}
	if got := quiz("vocab"); got != "plan_unavailable" {
		t.Fatalf("view = %q, want plan_unavailable", got)
	}
	before := home(http.MethodGet, h.handleHome)
	if before.MoreNewItems != moreNewItems {
		t.Errorf("home offers %d more, want %d", before.MoreNewItems, moreNewItems)
	}

	after := home(http.MethodPost, h.handleDailyPlanMore)
	if after.Plan.NewLimit != 1 || after.Plan.ExtraToday != moreNewItems || after.MoreNewItems != 0 {
		t.Errorf("home after asking = %+v offering %d, want the limit of 1 with %d extra and no offer", after.Plan, after.MoreNewItems, moreNewItems)
	}
	if after.WordPath.DaysLeft != before.WordPath.DaysLeft {
		t.Errorf("days left went from %d to %d; one generous day must not change the estimate", before.WordPath.DaysLeft, after.WordPath.DaysLeft)
	}
	if got := quiz("vocab"); got == "plan_unavailable" {
		t.Error("the drill is still stopped after asking for more")
	}
}

func TestHomeMoreNewItems(t *testing.T) {
	tests := []struct {
		name      string
		plan      study.DailyPlan
		available bool
		want      int
	}{
		{"room left", study.DailyPlan{NewLimit: 5, Introduced: 4}, true, 0},
		{"limit reached", study.DailyPlan{NewLimit: 5, Introduced: 5}, true, moreNewItems},
		{"extra items used up too", study.DailyPlan{NewLimit: 5, ExtraToday: 5, Introduced: 10}, true, moreNewItems},
		{"new items turned off", study.DailyPlan{}, true, 0},
		{"turned off, but added some today", study.DailyPlan{ExtraToday: 5, Introduced: 5}, true, moreNewItems},
		{"plan unavailable", study.DailyPlan{}, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := homeMoreNewItems(tt.plan, tt.available); got != tt.want {
				t.Errorf("homeMoreNewItems = %d, want %d", got, tt.want)
			}
		})
	}
}
