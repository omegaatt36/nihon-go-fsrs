package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var textFeatures = []Feature{
	Reading, Pronounce, Explain, Mnemonic, RolePlay, Story, LiveReview,
}

type fakeUsage struct {
	uses map[Feature]int
	err  error
}

func (f *fakeUsage) ReserveAIUse(_ context.Context, _ int64, feature Feature, _ string, limit int) (bool, error) {
	if f.err != nil || f.uses[feature] >= limit {
		return false, f.err
	}
	f.uses[feature]++
	return true, nil
}

func (f *fakeUsage) ReleaseAIUse(_ context.Context, _ int64, feature Feature, _ string) error {
	f.uses[feature]--
	return nil
}

func (f *fakeUsage) AIUses(_ context.Context, _ int64, feature Feature, _ string) (int, error) {
	return f.uses[feature], nil
}

func newTestService(t *testing.T, status int) (*Service, *fakeUsage) {
	t.Helper()
	usage := &fakeUsage{uses: make(map[Feature]int)}
	limits := make(map[Feature]int)
	for _, feature := range textFeatures {
		limits[feature] = 1000
	}
	s, err := New(Options{APIKey: "k", Usage: usage, DailyLimits: limits, Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.WriteHeader(status)
		_, _ = w.WriteString(geminiOK)
		return w.Result(), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	return s, usage
}

func ignoreAnswer(string) error { return nil }

func wantLimit(t *testing.T, err error, reason Reason) *LimitError {
	t.Helper()
	limit, ok := errors.AsType[*LimitError](err)
	if !ok || limit.Reason != reason {
		t.Fatalf("err = %v, want a limit error with reason %d", err, reason)
	}
	return limit
}

func TestNew(t *testing.T) {
	usage := &fakeUsage{}
	negative := map[Feature]int{Reading: -1}
	tests := []struct {
		name        string
		options     Options
		wantEnabled bool
		wantErr     bool
	}{
		{"no key needs no store", Options{}, false, false},
		{"key without usage store", Options{APIKey: "k"}, false, true},
		{"negative limit", Options{APIKey: "k", Usage: usage, DailyLimits: negative}, false, true},
		{"negative limit without a key", Options{DailyLimits: negative}, false, true},
		{"key with store", Options{APIKey: "k", Usage: usage}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New(tt.options)
			if s.Enabled() != tt.wantEnabled || s.Offers(Reading) != tt.wantEnabled || (err != nil) != tt.wantErr {
				t.Errorf("enabled = %v, err = %v; want %v, error %v", s.Enabled(), err, tt.wantEnabled, tt.wantErr)
			}
		})
	}
}

func TestDefaultModels(t *testing.T) {
	s, err := New(Options{APIKey: "k", Usage: &fakeUsage{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.text.endpoint, "/models/"+defaultTextModel+":generateContent") || s.live.model != defaultLiveModel {
		t.Errorf("text endpoint = %s, live model = %s", s.text.endpoint, s.live.model)
	}
}

func TestAskLimitsEveryFeaturePerHour(t *testing.T) {
	for _, feature := range textFeatures {
		t.Run(string(feature), func(t *testing.T) {
			s, usage := newTestService(t, http.StatusOK)
			call := Call{UserID: 7, Now: time.Now()}
			limit := hourlyLimits[feature].learner
			for i := range limit {
				if err := s.Ask(t.Context(), call, feature, Prompt{}, ignoreAnswer); err != nil {
					t.Fatalf("call %d: %v", i+1, err)
				}
			}
			if limit := wantLimit(t, s.Ask(t.Context(), call, feature, Prompt{}, ignoreAnswer), Hourly); limit.RetryAfter != time.Hour {
				t.Errorf("retry after %s, want an hour", limit.RetryAfter)
			}
			if feature != LiveReview && usage.uses[feature] != limit {
				t.Errorf("the refused call used the daily quota: %d uses, want %d", usage.uses[feature], limit)
			}
			if err := s.Ask(t.Context(), Call{UserID: 8, Now: call.Now}, feature, Prompt{}, ignoreAnswer); err != nil {
				t.Errorf("another learner: %v", err)
			}
			call.Now = call.Now.Add(time.Hour)
			if err := s.Ask(t.Context(), call, feature, Prompt{}, ignoreAnswer); err != nil {
				t.Errorf("an hour later: %v", err)
			}
		})
	}
}

func TestAskRefusesEveryFeatureWhileBusy(t *testing.T) {
	for _, feature := range textFeatures {
		t.Run(string(feature), func(t *testing.T) {
			s, usage := newTestService(t, http.StatusOK)
			places := s.answers
			if feature == Pronounce {
				places = s.scorings
			}
			for range callsAtOnce {
				places <- struct{}{}
			}
			call := Call{UserID: 7, Now: time.Now()}
			if limit := wantLimit(t, s.Ask(t.Context(), call, feature, Prompt{}, ignoreAnswer), Busy); limit.RetryAfter <= 0 || limit.RetryAfter > time.Minute {
				t.Errorf("retry after %s, want seconds", limit.RetryAfter)
			}
			if usage.uses[feature] != 0 {
				t.Error("the refused call used the daily quota")
			}
			<-places
			if err := s.Ask(t.Context(), call, feature, Prompt{}, ignoreAnswer); err != nil {
				t.Errorf("once a place is free: %v", err)
			}
		})
	}
}

func TestAskCountsOnlyAnsweredCalls(t *testing.T) {
	unreadable := errors.New("unreadable")
	tests := []struct {
		name   string
		status int
		read   func(string) error
		want   int
	}{
		{"answered", http.StatusOK, ignoreAnswer, 1},
		{"model failed", http.StatusInternalServerError, ignoreAnswer, 0},
		{"answer could not be read", http.StatusOK, func(string) error { return unreadable }, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, usage := newTestService(t, tt.status)
			err := s.Ask(t.Context(), Call{UserID: 7, Now: time.Now()}, Explain, Prompt{}, tt.read)
			if usage.uses[Explain] != tt.want || (err == nil) != (tt.want == 1) {
				t.Errorf("uses = %d, err = %v; want %d uses", usage.uses[Explain], err, tt.want)
			}
		})
	}
}

func TestAskDailyLimitEndsAtTheLearnersMidnight(t *testing.T) {
	s, _ := newTestService(t, http.StatusOK)
	s.limits = map[Feature]int{Explain: 1}
	now := time.Date(2026, 12, 15, 22, 30, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	call := Call{UserID: 7, Now: now}
	if err := s.Ask(t.Context(), call, Explain, Prompt{}, ignoreAnswer); err != nil {
		t.Fatal(err)
	}
	limit := wantLimit(t, s.Ask(t.Context(), call, Explain, Prompt{}, ignoreAnswer), Daily)
	if limit.Limit != 1 || limit.RetryAfter != 90*time.Minute {
		t.Errorf("limit = %+v, want 1 use and a retry in 90 minutes", limit)
	}
}

func TestAskStopsWhenUsageCannotBeRead(t *testing.T) {
	s, usage := newTestService(t, http.StatusOK)
	usage.err = errors.New("disk full")
	err := s.Ask(t.Context(), Call{UserID: 7, Now: time.Now()}, Explain, Prompt{}, func(string) error {
		t.Error("the model was asked")
		return nil
	})
	if !errors.Is(err, ErrUsageUnavailable) || !errors.Is(err, usage.err) {
		t.Errorf("err = %v, want ErrUsageUnavailable with its cause", err)
	}
}

func TestAskLimitsAFeatureTheAppAdds(t *testing.T) {
	const dictation Feature = "dictation"
	s, usage := newTestService(t, http.StatusOK)
	call := Call{UserID: 7, Now: time.Now()}
	if err := s.Ask(t.Context(), call, dictation, Prompt{}, ignoreAnswer); err == nil || s.Offers(dictation) {
		t.Fatal("a feature without a daily limit was asked")
	}
	s, err := New(Options{APIKey: "k", Usage: usage, DailyLimits: map[Feature]int{dictation: 1000}, Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		_, _ = w.WriteString(geminiOK)
		return w.Result(), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	for i := range ownFeatureHourly.learner {
		if err := s.Ask(t.Context(), call, dictation, Prompt{}, ignoreAnswer); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	if limit := wantLimit(t, s.Ask(t.Context(), call, dictation, Prompt{}, ignoreAnswer), Hourly); limit.RetryAfter != time.Hour {
		t.Errorf("retry after %s, want an hour", limit.RetryAfter)
	}
}
