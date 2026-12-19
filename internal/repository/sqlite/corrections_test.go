package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestCorrectionsKeepOnePerSentence(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	at := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)

	first, err := s.SaveCorrection(ctx, 7, domain.Correction{Said: "コーヒーがください。", Target: "コーヒーをください。", Meaning: "請給我咖啡。", Note: "を", Created: at})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.SaveCorrection(ctx, 7, domain.Correction{Said: "コーヒーください。", Target: "コーヒーをください。", Meaning: "請給我咖啡。", Created: at.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID || !again.Created.Equal(at) {
		t.Errorf("saved again = %+v, want id %d and the first save's time", again, first.ID)
	}
	if _, err := s.SaveCorrection(ctx, 8, domain.Correction{Said: "x", Target: "コーヒーをください。", Meaning: "y", Created: at}); err != nil {
		t.Fatal(err)
	}

	got, err := s.Corrections(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Said != "コーヒーください。" || got[0].Note != "" {
		t.Fatalf("corrections = %+v, want the one sentence with the latest said and note", got)
	}

	tests := []struct {
		name   string
		userID int64
		id     int64
		found  bool
	}{
		{"another learner's", 8, first.ID, false},
		{"own", 7, first.ID, true},
		{"already gone", 7, first.ID, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, err := s.DeleteCorrection(ctx, tt.userID, tt.id)
			if err != nil || found != tt.found {
				t.Errorf("DeleteCorrection = %v, %v; want %v", found, err, tt.found)
			}
		})
	}
	if left, _ := s.Corrections(ctx, 8); len(left) != 1 {
		t.Errorf("learner 8 has %d corrections, want theirs kept", len(left))
	}
}
