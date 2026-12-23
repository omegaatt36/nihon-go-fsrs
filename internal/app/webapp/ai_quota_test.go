package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// fakeAIUsage is an in-memory domain.AIUsageStore keyed like the SQLite table.
type fakeAIUsage struct {
	mu     sync.Mutex
	counts map[aiUsageKey]int
	days   []string
}

type aiUsageKey struct {
	userID  int64
	feature domain.AIFeature
	day     string
}

func newFakeAIUsage() *fakeAIUsage {
	return &fakeAIUsage{counts: make(map[aiUsageKey]int)}
}

func (f *fakeAIUsage) ReserveAIUse(_ context.Context, userID int64, feature domain.AIFeature, day string, limit int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.days = append(f.days, day)
	key := aiUsageKey{userID, feature, day}
	if f.counts[key] >= limit {
		return false, nil
	}
	f.counts[key]++
	return true, nil
}

func (f *fakeAIUsage) ReleaseAIUse(_ context.Context, userID int64, feature domain.AIFeature, day string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aiUsageKey{userID, feature, day}
	if f.counts[key] > 0 {
		f.counts[key]--
	}
	return nil
}

func (f *fakeAIUsage) AIUses(_ context.Context, userID int64, feature domain.AIFeature, day string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[aiUsageKey{userID, feature, day}], nil
}

func (f *fakeAIUsage) total(feature domain.AIFeature) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for key, count := range f.counts {
		if key.feature == feature {
			n += count
		}
	}
	return n
}

const heardReply = `{"candidates":[{"content":{"parts":[{"text":"{\"heard\":\"なに\"}"}]}}]}`

func newPronounceQuotaHandler(t *testing.T, status, limit int) (*Handler, *fakeAIUsage) {
	t.Helper()
	gemini := newFakeGemini(t, status, heardReply)
	h := newLiveTestHandler(t, true, "", gemini)
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"
	usage := newFakeAIUsage()
	h.aiUsage = usage
	h.aiLimits = map[domain.AIFeature]int{domain.AIPronounce: limit}
	return h, usage
}

func TestAIDailyLimitStopsCallsUntilTomorrow(t *testing.T) {
	h, usage := newPronounceQuotaHandler(t, http.StatusOK, 2)
	query := url.Values{"text": {"何"}, "kana": {"なに"}}
	for i := range 2 {
		if rec := postPronounce(h, 0, query, testWAV(16000)); rec.Code != http.StatusOK {
			t.Fatalf("call %d within the limit: status %d, %s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := postPronounce(h, 0, query, testWAV(16000))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("over the limit: status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if !strings.Contains(rec.Body.String(), "2 次額度") {
		t.Errorf("message does not name the daily limit: %s", rec.Body.String())
	}
	if got := usage.total(domain.AIPronounce); got != 2 {
		t.Errorf("counted %d calls, want 2", got)
	}
}

func TestAIDailyLimitReturnsCallWhenModelFails(t *testing.T) {
	h, usage := newPronounceQuotaHandler(t, http.StatusInternalServerError, 1)
	rec := postPronounce(h, 0, url.Values{"text": {"何"}, "kana": {"なに"}}, testWAV(16000))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", rec.Code)
	}
	if got := usage.total(domain.AIPronounce); got != 0 {
		t.Errorf("a failed model call kept %d of the quota", got)
	}
}

func TestAIDailyLimitZeroTurnsFeatureOff(t *testing.T) {
	h, usage := newPronounceQuotaHandler(t, http.StatusOK, 0)
	if h.aiAvailable(t.Context(), 0, domain.AIPronounce) {
		t.Error("feature is offered with a daily limit of 0")
	}
	if !h.aiAvailable(t.Context(), 0, domain.AIReading) {
		t.Error("other features lost their default limit")
	}
	rec := postPronounce(h, 0, url.Values{"text": {"何"}}, testWAV(16000))
	if rec.Code != http.StatusForbidden || len(usage.days) != 0 {
		t.Errorf("status %d, reservations %d; want 403 and none", rec.Code, len(usage.days))
	}
}

func TestLiveDailyLimit(t *testing.T) {
	t.Run("counts a learner's session", func(t *testing.T) {
		h := newLiveTestHandler(t, false, "7", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
		usage := newFakeAIUsage()
		h.aiUsage = usage
		if rec := postLiveToken(h, 7); rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		if got := usage.total(domain.AILive); got != 1 {
			t.Errorf("counted %d sessions, want 1", got)
		}
	})
	t.Run("refuses once used up", func(t *testing.T) {
		h := newLiveTestHandler(t, false, "7", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
		h.aiLimits = map[domain.AIFeature]int{domain.AILive: 1}
		day := time.Now().Format(time.DateOnly)
		if ok, _ := h.aiUsage.ReserveAIUse(context.Background(), 7, domain.AILive, day, 1); !ok {
			t.Fatal("seed reservation refused")
		}
		if rec := postLiveToken(h, 7); rec.Code != http.StatusTooManyRequests {
			t.Errorf("status %d, want 429", rec.Code)
		}
	})
	t.Run("returns the session when minting fails", func(t *testing.T) {
		h := newLiveTestHandler(t, false, "7", newFakeGemini(t, http.StatusInternalServerError, `{}`))
		usage := newFakeAIUsage()
		h.aiUsage = usage
		if rec := postLiveToken(h, 7); rec.Code != http.StatusBadGateway {
			t.Fatalf("status %d, want 502", rec.Code)
		}
		if got := usage.total(domain.AILive); got != 0 {
			t.Errorf("a failed mint kept %d of the quota", got)
		}
	})
	t.Run("admin is exempt", func(t *testing.T) {
		h := newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
		h.adminID = 42
		usage := newFakeAIUsage()
		h.aiUsage = usage
		if rec := postLiveToken(h, 42); rec.Code != http.StatusOK || len(usage.days) != 0 {
			t.Errorf("status %d, reservations %d; want 200 and none", rec.Code, len(usage.days))
		}
	})
}

func TestAIQuotaDayFollowsLearnerZone(t *testing.T) {
	h := newTestHandlerWithDB(t)
	if err := h.scheduler.SaveDailyPlan(context.Background(), 5, study.DailyPlan{NewLimit: 10, Timezone: "Pacific/Kiritimati"}); err != nil {
		t.Fatal(err)
	}
	// 11:00 UTC on Dec 15 is already Dec 16 at UTC+14.
	now := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := h.learnerNow(req, 5, now).Format(time.DateOnly); got != "2026-12-16" {
		t.Errorf("learner day = %s, want 2026-12-16", got)
	}
}

func TestNewHandlerAIConfig(t *testing.T) {
	base := func() Params {
		return Params{Allowlist: NewAllowlist(""), Sessions: NewSessionStore(newMemorySessionRepo())}
	}
	tests := []struct {
		name    string
		edit    func(*Params)
		wantErr bool
	}{
		{"no key needs no store", func(*Params) {}, false},
		{"key without usage store", func(p *Params) { p.GeminiAPIKey = "k" }, true},
		{"negative limit", func(p *Params) {
			p.GeminiAPIKey, p.AIUsage = "k", newFakeAIUsage()
			p.AIDailyLimits = map[domain.AIFeature]int{domain.AIReading: -1}
		}, true},
		{"key with store", func(p *Params) { p.GeminiAPIKey, p.AIUsage = "k", newFakeAIUsage() }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := base()
			tt.edit(&p)
			h, err := newHandler(p)
			if h != nil {
				h.sessions.Close()
			}
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDefaultTextModel(t *testing.T) {
	if got := newReadingTutor("k", "").endpoint; !strings.Contains(got, "/models/"+defaultGeminiTextModel+":generateContent") {
		t.Errorf("endpoint = %s", got)
	}
}
