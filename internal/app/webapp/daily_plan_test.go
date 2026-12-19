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
			var body struct{ View string }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode: %v: %s", err, rec.Body.String())
			}
			if body.View != "plan_unavailable" {
				t.Errorf("view = %q, want plan_unavailable", body.View)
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
