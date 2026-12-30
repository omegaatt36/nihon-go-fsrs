package progress

import (
	"context"
	"errors"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestFocusedSeries(t *testing.T) {
	primer1 := textbook(1, "Primer 1", 2, []string{"a\ta"}, []string{"b\tb"})
	primer2 := textbook(2, "Primer 2", 1, []string{"c\tc"})
	reader := textbook(3, "Reader", 1, []string{"d\td"})
	tests := []struct {
		name       string
		focus      string
		wantSeries string
		wantOK     bool
	}{
		{name: "no focus picks the first series", wantSeries: "Primer", wantOK: true},
		{name: "series track", focus: SeriesTrackID("Reader"), wantSeries: "Reader", wantOK: true},
		{name: "volume track names its series", focus: CourseTrackID(2), wantSeries: "Primer", wantOK: true},
		{name: "word list focus has no series", focus: "n5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			books := NewTextbooks(stubCourses{courses: []course.Course{primer1, primer2, reader}}, func(context.Context, int64) string { return tt.focus })
			series, ok, err := books.FocusedSeries(context.Background(), 7)
			if err != nil {
				t.Fatalf("FocusedSeries: %v", err)
			}
			if ok != tt.wantOK || series.Name != tt.wantSeries {
				t.Errorf("FocusedSeries = %q, %v; want %q, %v", series.Name, ok, tt.wantSeries, tt.wantOK)
			}
		})
	}
}

func TestFocusedSeriesWithoutTextbooks(t *testing.T) {
	_, ok, err := NewTextbooks(nil, nil).FocusedSeries(context.Background(), 7)
	if err != nil || ok {
		t.Errorf("FocusedSeries = %v, %v; want no series and no error", ok, err)
	}
}

func TestFocusedSeriesReportsReadErrors(t *testing.T) {
	failure := errors.New("disk gone")
	_, _, err := NewTextbooks(stubCourses{err: failure}, nil).FocusedSeries(context.Background(), 7)
	if !errors.Is(err, failure) {
		t.Errorf("FocusedSeries error = %v, want %v", err, failure)
	}
}
