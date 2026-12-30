package webapp

import (
	"fmt"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestSummaryAnnouncesAMilestoneOnceAndStatsListIt(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	for i := range 10 {
		key := fmt.Sprintf("語%d\tご%d", i, i)
		next := study.Progress{ItemKind: domain.ItemVocab, ItemKey: key, Direction: "kanji_to_reading", State: fsrs.Review, LastSeen: now, DueAt: now.Add(24 * time.Hour), Correct: 1}
		if err := store.RecordAnswerOnce(ctx, study.Progress{}, next, true, study.InputChoice, true, "", ""); err != nil {
			t.Fatal(err)
		}
	}

	got := postSummary(t, h, "correct=10", "total=10", "kind=due")
	if len(got.Milestones) != 1 || got.Milestones[0].Kind != learner.MilestoneWords || got.Milestones[0].Count != 10 || got.Milestones[0].ReachedAt == nil {
		t.Fatalf("summary milestones = %+v, want 10 mastered words, dated", got.Milestones)
	}
	if again := postSummary(t, h, "correct=0", "total=0", "kind=due"); len(again.Milestones) != 0 {
		t.Errorf("second summary milestones = %+v, want none", again.Milestones)
	}

	stats := decodeEnvelope[statsView](t, serve(t, h.handleStats, "/ui/api/stats", nil)).Data
	m := stats.Milestones
	if m == nil || len(m.Reached) != 1 || m.Reached[0].Count != 10 || m.Words != 10 || m.Next != 25 {
		t.Errorf("stats milestones = %+v, want 10 words reached and 25 next", m)
	}
}

func TestMilestonesNameAFinishedLessonUntilItsCourseIsRemoved(t *testing.T) {
	h := &Handler{}
	courses := map[int64]course.Course{7: {ID: 7, Title: "初級日語 2", Series: "初級日語", Volume: 2}}
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	v, ok := h.describeMilestone(learner.LessonMilestone(7, 3).ID, at, courses)
	if !ok || v.Lesson != 3 || v.Volume != 2 || v.Book != "初級日語" || v.ReachedAt == nil || !v.ReachedAt.Equal(at) {
		t.Errorf("describeMilestone = %+v, %v; want lesson 3 of volume 2 of 初級日語", v, ok)
	}
	if _, ok := h.describeMilestone(learner.LessonMilestone(8, 1).ID, at, courses); ok {
		t.Error("a milestone of a removed course is still described")
	}
	if v, ok := h.describeMilestone(learner.WordsMilestone(50).ID, time.Time{}, courses); !ok || v.ReachedAt != nil {
		t.Errorf("an undated milestone = %+v, %v; want no date", v, ok)
	}
}

func TestMilestonesNameTheWordLevelsTheLanguageHas(t *testing.T) {
	h := newTestHandler(t)
	if v, ok := h.describeMilestone("level:n5", time.Time{}, nil); !ok || v.Level != "N5" {
		t.Errorf("describeMilestone(level:n5) = %+v, %v; want N5", v, ok)
	}
	if v, ok := h.describeMilestone("level:b1", time.Time{}, nil); ok {
		t.Errorf("describeMilestone(level:b1) = %+v, want nothing for a level Japanese lacks", v)
	}
}
