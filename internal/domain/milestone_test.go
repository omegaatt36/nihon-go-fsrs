package domain

import "testing"

func TestParseMilestoneReadsBackEveryKind(t *testing.T) {
	for _, m := range []Milestone{WordsMilestone(50), LevelMilestone(SetN5), LessonMilestone(7, 3)} {
		got, err := ParseMilestone(m.ID)
		if err != nil || got != m {
			t.Errorf("ParseMilestone(%q) = %+v, %v; want %+v", m.ID, got, err, m)
		}
	}
	for _, id := range []string{"", "backfill", "words:", "words:0", "level:", "lesson:7", "lesson:x:3", "lesson:7:0"} {
		if _, err := ParseMilestone(id); err == nil {
			t.Errorf("ParseMilestone(%q) succeeded, want an error", id)
		}
	}
}
