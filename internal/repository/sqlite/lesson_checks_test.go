package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestSaveLessonCheckKeepsBestAndFirstPass(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	at := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		correct, total int
		wantCorrect    int
		wantTotal      int
		wantPassedAt   time.Time
	}{
		{"first try fails", 5, 10, 5, 10, time.Time{}},
		{"better try passes", 8, 10, 8, 10, at.Add(time.Hour)},
		{"worse try keeps best and pass", 2, 10, 8, 10, at.Add(time.Hour)},
		{"perfect try keeps first pass time", 6, 6, 6, 6, at.Add(time.Hour)},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := at.Add(time.Duration(i) * time.Hour)
			got, err := s.SaveLessonCheck(ctx, 7, domain.LessonCheck{CourseID: 3, Lesson: 2, Correct: tt.correct, Total: tt.total}, now)
			if err != nil {
				t.Fatal(err)
			}
			if got.Correct != tt.wantCorrect || got.Total != tt.wantTotal || !got.PassedAt.Equal(tt.wantPassedAt) {
				t.Errorf("saved = %d/%d passed %v, want %d/%d passed %v", got.Correct, got.Total, got.PassedAt, tt.wantCorrect, tt.wantTotal, tt.wantPassedAt)
			}
		})
	}

	if _, err := s.SaveLessonCheck(ctx, 8, domain.LessonCheck{CourseID: 3, Lesson: 2, Correct: 1, Total: 10}, at); err != nil {
		t.Fatal(err)
	}
	got, err := s.LessonChecks(ctx, 7, 3)
	if err != nil {
		t.Fatal(err)
	}
	if c := got[2]; len(got) != 1 || c.Correct != 6 || !c.Passed() {
		t.Errorf("LessonChecks = %+v, want learner 7's passed lesson 2 only", got)
	}
}
