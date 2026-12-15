package sqlite

import (
	"context"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestAIUsageDailyQuota(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	reserve := func(userID int64, feature domain.AIFeature, day string, limit int) bool {
		t.Helper()
		ok, err := s.ReserveAIUse(ctx, userID, feature, day, limit)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	for i := range 2 {
		if !reserve(7, domain.AIReading, "2026-12-15", 2) {
			t.Fatalf("call %d refused within the limit", i+1)
		}
	}
	tests := []struct {
		name    string
		userID  int64
		feature domain.AIFeature
		day     string
		limit   int
		want    bool
	}{
		{"limit used up", 7, domain.AIReading, "2026-12-15", 2, false},
		{"next day starts over", 7, domain.AIReading, "2026-12-16", 2, true},
		{"other feature has its own quota", 7, domain.AIPronounce, "2026-12-15", 2, true},
		{"other learner has its own quota", 8, domain.AIReading, "2026-12-15", 2, true},
		{"zero limit turns the feature off", 9, domain.AIReading, "2026-12-15", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reserve(tt.userID, tt.feature, tt.day, tt.limit); got != tt.want {
				t.Errorf("ReserveAIUse = %v, want %v", got, tt.want)
			}
		})
	}

	if err := s.ReleaseAIUse(ctx, 7, domain.AIReading, "2026-12-15"); err != nil {
		t.Fatal(err)
	}
	if !reserve(7, domain.AIReading, "2026-12-15", 2) {
		t.Error("a released call was not returned to the quota")
	}
	for range 3 {
		if err := s.ReleaseAIUse(ctx, 8, domain.AIReading, "2026-12-15"); err != nil {
			t.Fatal(err)
		}
	}
	if !reserve(8, domain.AIReading, "2026-12-15", 1) || reserve(8, domain.AIReading, "2026-12-15", 1) {
		t.Error("extra releases pushed the count below zero")
	}
}
